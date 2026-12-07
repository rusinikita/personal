package planning

// GET /web/plan/feed.ics: the plan as an iCalendar feed, one event per block
// with a slot, opened with the screen key (see Calendar feed in
// docs/functions/planning-spec.md).

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"personal/action/auth"
	"personal/action/webui"
	"personal/domain"
	"personal/gateways"
)

// feedHistory is how long done blocks of ended plans stay in the feed.
const feedHistory = 14 * 24 * time.Hour

// feedRefresh is the refresh hint of the feed.
const feedRefresh = "PT5M"

// FeedWebHandler renders GET /web/plan/feed.ics.
func FeedWebHandler(c *gin.Context) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}
	userID := webui.CurrentUserID(c)
	at := now()

	from := at.Add(-feedHistory)
	plans, err := db.ListPlans(ctx, domain.PlanFilter{UserID: userID, EndsFrom: &from})
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load plans: %v", err)
		return
	}
	var blocks []domain.PlanBlock
	for i := range plans {
		plan, err := withBlocks(ctx, db, userID, &plans[i])
		if err != nil {
			c.String(http.StatusInternalServerError, "Failed to load plan: %v", err)
			return
		}
		for _, b := range plan.Blocks {
			// Blocks past the plan's end would mark time busy that a new
			// plan will likely take over.
			if b.StartsAt != nil && b.EndsAt != nil && !(!b.Done() && PastEnd(plan, b)) {
				blocks = append(blocks, b)
			}
		}
	}

	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/calendar; charset=utf-8", []byte(BuildFeed(blocks, at, auth.BaseAuthURL)))
}

// BuildFeed renders the VCALENDAR of the given laid-out blocks; baseURL
// builds the links and the UID host.
func BuildFeed(blocks []domain.PlanBlock, stamp time.Time, baseURL string) string {
	host := "personal"
	if u, err := url.Parse(baseURL); err == nil && u.Host != "" {
		host = u.Host
	}

	var w icsWriter
	w.line("BEGIN:VCALENDAR")
	w.line("VERSION:2.0")
	w.line("PRODID:-//personal//plan//RU")
	w.line("CALSCALE:GREGORIAN")
	w.line("METHOD:PUBLISH")
	w.line("X-WR-CALNAME:План")
	w.line("X-WR-TIMEZONE:" + displayTimezone)
	w.line("REFRESH-INTERVAL;VALUE=DURATION:" + feedRefresh)
	w.line("X-PUBLISHED-TTL:" + feedRefresh)
	for _, b := range blocks {
		summary := b.Title
		if b.Done() {
			summary = "✓ " + summary
		}
		details := []string{blockMeta(b)}
		if b.TypeName != nil {
			details[0] = *b.TypeName + " · " + details[0]
		}
		blockURL := fmt.Sprintf("%s/web/plan/blocks/%d", baseURL, b.ID)
		if !b.Done() {
			details = append(details,
				"",
				"Выполнено: "+blockURL+"/done",
				"Выполнено с заметкой: "+blockURL,
				"План: "+baseURL+planPagePath,
			)
		}

		w.line("BEGIN:VEVENT")
		w.line(fmt.Sprintf("UID:plan-block-%d@%s", b.ID, host))
		w.line("DTSTAMP:" + icsTime(stamp))
		w.line("DTSTART:" + icsTime(*b.StartsAt))
		w.line("DTEND:" + icsTime(*b.EndsAt))
		w.line("SUMMARY:" + icsText(summary))
		w.line("DESCRIPTION:" + icsText(strings.Join(details, "\n")))
		w.line("URL:" + blockURL)
		w.line("TRANSP:OPAQUE")
		w.line("END:VEVENT")
	}
	w.line("END:VCALENDAR")
	return w.String()
}

func icsTime(t time.Time) string {
	return t.UTC().Format("20060102T150405Z")
}

// icsText escapes a TEXT value (RFC 5545 §3.3.11).
func icsText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\n", `\n`).Replace(s)
}

// icsWriter writes content lines folded at 75 octets with CRLF endings.
type icsWriter struct {
	strings.Builder
}

func (w *icsWriter) line(s string) {
	const limit = 75
	first := true
	for {
		max := limit
		if !first {
			max = limit - 1 // the leading space of a continuation line
		}
		if len(s) <= max {
			if !first {
				w.WriteString(" ")
			}
			w.WriteString(s + "\r\n")
			return
		}
		cut := max
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		if !first {
			w.WriteString(" ")
		}
		w.WriteString(s[:cut] + "\r\n")
		s = s[cut:]
		first = false
	}
}
