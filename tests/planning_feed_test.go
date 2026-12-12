package tests

// Covers GET /web/plan/feed.ics from docs/functions/planning-spec.md.

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"personal/domain"
	"personal/gateways"
)

// feedEvent is one VEVENT of the feed, property name → value.
type feedEvent map[string]string

// parseFeed unfolds the feed's lines and returns its events.
func (s *IntegrationTestSuite) parseFeed(body string) []feedEvent {
	require.True(s.T(), strings.HasPrefix(body, "BEGIN:VCALENDAR\r\n"))
	require.True(s.T(), strings.HasSuffix(body, "END:VCALENDAR\r\n"))
	var events []feedEvent
	var current feedEvent
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n ", ""), "\r\n") {
		switch {
		case line == "BEGIN:VEVENT":
			current = feedEvent{}
		case line == "END:VEVENT":
			events = append(events, current)
			current = nil
		case current != nil:
			name, value, ok := strings.Cut(line, ":")
			require.True(s.T(), ok, line)
			current[name] = value
		}
	}
	return events
}

// feedEvents fetches the feed with the user's key and returns its events by block id.
func (s *IntegrationTestSuite) feedEvents(ctx context.Context) map[int64]feedEvent {
	w := serve(s.screenRouter(), http.MethodGet, "/web/plan/feed.ics?key="+s.screenKey(ctx), nil)
	require.Equal(s.T(), http.StatusOK, w.Code)
	events := map[int64]feedEvent{}
	for _, e := range s.parseFeed(w.Body.String()) {
		var id int64
		_, err := fmt.Sscanf(e["UID"], "plan-block-%d@", &id)
		require.NoError(s.T(), err, e["UID"])
		events[id] = e
	}
	return events
}

func icsUTC(t require.TestingT, rfc3339 string) string {
	parsed, err := time.Parse(time.RFC3339, rfc3339)
	require.NoError(t, err)
	return parsed.UTC().Format("20060102T150405Z")
}

func (s *IntegrationTestSuite) TestPlanFeed_Auth() {
	ctx := s.Context()
	r := s.screenRouter()
	s.createPlan(ctx, "Фокус", inDays(7), planBlock(s.planActivity(ctx, "Греческий"), "Карточки", "vital"))

	w := serve(r, http.MethodGet, "/web/plan/feed.ics?key="+s.screenKey(ctx), nil)
	require.Equal(s.T(), http.StatusOK, w.Code)
	assert.Equal(s.T(), "text/calendar; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Contains(s.T(), w.Body.String(), "X-WR-CALNAME:План\r\n")
	assert.Contains(s.T(), w.Body.String(), "REFRESH-INTERVAL;VALUE=DURATION:PT5M\r\n")

	assert.Equal(s.T(), http.StatusUnauthorized, serve(r, http.MethodGet, "/web/plan/feed.ics", nil).Code)
	assert.Equal(s.T(), http.StatusUnauthorized, serve(r, http.MethodGet, "/web/plan/feed.ics?key=nonsense", nil).Code)

	req := httptest.NewRequest(http.MethodGet, "/web/plan/feed.ics", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "any"})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(s.T(), http.StatusUnauthorized, rec.Code, "a session cookie without a key")
}

func (s *IntegrationTestSuite) TestPlanFeed_Events() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	now := time.Now().UTC()
	day := s.dayType(ctx)
	doneBlock := func(title string) domain.PlanBlock {
		pointID := s.createPoint(ctx, greek)
		return domain.PlanBlock{ActivityID: greek, Title: title, Priority: domain.PlanBlockPriorityVital, TypeID: &day, ProgressPointID: &pointID}
	}

	old := s.seedEndedPlan(ctx, "15 дней назад", now.AddDate(0, 0, -20), now.AddDate(0, 0, -15), doneBlock("Давно"))
	recent := s.seedEndedPlan(ctx, "13 дней назад", now.AddDate(0, 0, -14), now.AddDate(0, 0, -13), doneBlock("Недавно"),
		domain.PlanBlock{ActivityID: greek, Title: "Не сделан в прошлом", Priority: domain.PlanBlockPriorityVital, TypeID: &day})
	plan := s.createPlan(ctx, "Фокус", inDays(7),
		planBlock(greek, "Карточки", "vital"), planBlock(greek, "Звонок, врач; анализы", "important"),
		planBlock(greek, "C", "vital"), planBlock(greek, "D", "vital"))
	s.markDone(ctx, plan.Blocks[0].ID)
	untyped := &domain.PlanBlock{UserID: gateways.UserIDFromContext(ctx), PlanID: plan.ID, Position: 9, ActivityID: greek, Title: "Без типа", Priority: domain.PlanBlockPriorityOptional}
	_, err := s.Repo().CreatePlanBlock(ctx, untyped)
	require.NoError(s.T(), err)

	otherCtx := s.otherUserContext(ctx)
	foreign := s.createPlan(otherCtx, "Чужой", inDays(7), planBlock(s.planActivity(otherCtx, "Зал"), "Чужой блок", "vital"))

	events := s.feedEvents(ctx)
	shown := s.shownBlocks(ctx)

	s.Run("one event per laid-out pending block and per done block, untyped ones as default", func() {
		expected := []int64{plan.Blocks[0].ID, plan.Blocks[1].ID, plan.Blocks[2].ID, plan.Blocks[3].ID, recent.Blocks[0].ID, untyped.ID}
		assert.Len(s.T(), events, len(expected))
		for _, id := range expected {
			assert.Contains(s.T(), events, id)
		}
		assert.Contains(s.T(), events[untyped.ID]["DESCRIPTION"], "default · Греческий · optional")
		assert.NotContains(s.T(), events, recent.Blocks[1].ID, "pending in an ended plan")
		assert.NotContains(s.T(), events, old.Blocks[0].ID, "ended 15 days ago")
		assert.NotContains(s.T(), events, foreign.Blocks[0].ID, "another user's")
	})

	s.Run("times, title and links", func() {
		pending := events[plan.Blocks[2].ID]
		assert.True(s.T(), strings.HasPrefix(pending["UID"], fmt.Sprintf("plan-block-%d@", plan.Blocks[2].ID)))
		assert.Equal(s.T(), icsUTC(s.T(), shown["C"].StartsAt), pending["DTSTART"])
		assert.Equal(s.T(), icsUTC(s.T(), shown["C"].EndsAt), pending["DTEND"])
		assert.Equal(s.T(), "C", pending["SUMMARY"])
		description := pending["DESCRIPTION"]
		assert.Contains(s.T(), description, "день · Греческий · vital")
		assert.Regexp(s.T(), fmt.Sprintf(`\\nВыполнено: \S*/web/plan/blocks/%d/done\\n`, plan.Blocks[2].ID), description)
		assert.Regexp(s.T(), fmt.Sprintf(`\\nВыполнено с заметкой: \S*/web/plan/blocks/%d\\n`, plan.Blocks[2].ID), description)
		assert.Regexp(s.T(), `\\nПлан: \S*/web/plan$`, description)

		done := events[plan.Blocks[0].ID]
		assert.Equal(s.T(), "✓ Карточки", done["SUMMARY"])
		assert.Equal(s.T(), icsUTC(s.T(), shown["Карточки"].StartsAt), done["DTSTART"])
		assert.NotContains(s.T(), done["DESCRIPTION"], "Выполнено")
		assert.Equal(s.T(), "✓ Недавно", events[recent.Blocks[0].ID]["SUMMARY"])
	})

	s.Run("text is escaped and long lines are folded", func() {
		assert.Equal(s.T(), `Звонок\, врач\; анализы`, events[plan.Blocks[1].ID]["SUMMARY"])
		body := serve(s.screenRouter(), http.MethodGet, "/web/plan/feed.ics?key="+s.screenKey(ctx), nil).Body.String()
		folded := false
		for _, line := range strings.Split(body, "\r\n") {
			assert.LessOrEqual(s.T(), len(line), 75, line)
			folded = folded || strings.HasPrefix(line, " ")
		}
		assert.True(s.T(), folded, "the descriptions are long enough to fold")
	})

	s.Run("a raise swaps DTSTART of the two events, UIDs unchanged", func() {
		w := serve(s.planRouter(ctx), http.MethodPost, fmt.Sprintf("/web/plan/blocks/%d/raise", plan.Blocks[3].ID), url.Values{})
		require.Equal(s.T(), http.StatusSeeOther, w.Code)

		after := s.feedEvents(ctx)
		assert.Equal(s.T(), events[plan.Blocks[1].ID]["DTSTART"], after[plan.Blocks[3].ID]["DTSTART"])
		assert.Equal(s.T(), events[plan.Blocks[3].ID]["DTSTART"], after[plan.Blocks[1].ID]["DTSTART"])
		assert.Equal(s.T(), events[plan.Blocks[3].ID]["UID"], after[plan.Blocks[3].ID]["UID"])
	})
}

func (s *IntegrationTestSuite) TestPlanFeed_PastEnd() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	// A window only on the weekday three days ahead: the block is laid out
	// past the end of a plan that ends in an hour, so the feed leaves it out.
	loc, err := time.LoadLocation("Asia/Nicosia")
	require.NoError(s.T(), err)
	weekday := int(time.Now().In(loc).AddDate(0, 0, 3).Weekday())
	if weekday == 0 {
		weekday = 7
	}
	later := s.blockType(ctx, "later", domain.PlanBlockSchedule{DurationMinutes: 30, Weekdays: []int{weekday}, WindowStart: "00:00", WindowEnd: "23:59"})
	s.createPlan(ctx, "Фокус", time.Now().Add(time.Hour).Format(time.RFC3339), withType(planBlock(greek, "Не влезет", "vital"), later))

	assert.Empty(s.T(), s.feedEvents(ctx))
}

func (s *IntegrationTestSuite) TestPlanFeed_Empty() {
	ctx := s.Context()
	w := serve(s.screenRouter(), http.MethodGet, "/web/plan/feed.ics?key="+s.screenKey(ctx), nil)
	require.Equal(s.T(), http.StatusOK, w.Code)
	assert.Empty(s.T(), s.parseFeed(w.Body.String()))
	assert.Contains(s.T(), w.Body.String(), "VERSION:2.0\r\n")
}

func (s *IntegrationTestSuite) TestPlanFeed_Missed() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	plan := s.createPlan(ctx, "Фокус", inDays(7), planBlock(greek, "Обычный", "vital"))
	s.seedMissedBlock(ctx, plan.ID, greek, "Прошедшая")
	missed := s.shownBlocks(ctx)["Прошедшая"]
	require.True(s.T(), missed.Missed)

	event, ok := s.feedEvents(ctx)[missed.ID]
	require.True(s.T(), ok, "a missed block stays in the feed")
	assert.Equal(s.T(), icsUTC(s.T(), missed.StartsAt), event["DTSTART"])
	assert.Equal(s.T(), icsUTC(s.T(), missed.EndsAt), event["DTEND"])
	assert.Contains(s.T(), event["DESCRIPTION"], fmt.Sprintf("/web/plan/blocks/%d/done", missed.ID))
}
