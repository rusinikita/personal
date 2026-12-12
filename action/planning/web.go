// Package planning's tablet page: GET /web/plan shows the plan of the
// period with done / done with a comment on the current block, the pending
// blocks by slot with «↑» on active types, achievements of the planned activities and
// quick diary and idea forms; POST /web/plan/blocks/{id}/done and /raise act
// on a block, GET /web/plan/blocks/{id}/done is the calendar's done link.
package planning

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"personal/action/achievements"
	"personal/action/profile"
	"personal/action/webui"
	"personal/domain"
	"personal/gateways"
)

var planNav = webui.BuildNav(webui.NavPlan)

// planPagePath is where the plan page and its forms return to.
const planPagePath = "/web/plan"

// weekdaysRu are short Russian weekday names, Sunday first like time.Weekday.
var weekdaysRu = [...]string{"вс", "пн", "вт", "ср", "чт", "пт", "сб"}

// dayLabel formats t as «вс 06.12» in the display timezone.
func dayLabel(t time.Time, loc *time.Location) string {
	t = t.In(loc)
	return weekdaysRu[t.Weekday()] + " " + t.Format("02.01")
}

// slotLabel is «пн 07.12, 18:00–18:45» for a block with a slot, empty
// otherwise. A missed block adds «, прошёл»; a pending bounded block adds its
// bounds in brackets, short (see boundLabel), unless they equal the slot:
// «(15:00–16:00)», «(с 19.12)», «(до чт 17.12, 12:00)».
func slotLabel(b domain.PlanBlock, loc *time.Location) string {
	if b.StartsAt == nil || b.EndsAt == nil {
		return ""
	}
	label := dayLabel(*b.StartsAt, loc) + ", " + b.StartsAt.In(loc).Format("15:04") + "–" + b.EndsAt.In(loc).Format("15:04")
	switch {
	case b.Done():
	case b.Missed:
		label += ", прошёл"
	case b.NotBefore != nil && b.NotAfter != nil:
		if !b.NotBefore.Equal(*b.StartsAt) || !b.NotAfter.Equal(*b.EndsAt) {
			label += " (" + boundLabel(*b.NotBefore, *b.StartsAt, loc) + "–" + boundLabel(*b.NotAfter, *b.StartsAt, loc) + ")"
		}
	case b.NotBefore != nil:
		label += " (с " + boundLabel(*b.NotBefore, *b.StartsAt, loc) + ")"
	case b.NotAfter != nil:
		label += " (до " + boundLabel(*b.NotAfter, *b.StartsAt, loc) + ")"
	}
	return label
}

// boundLabel is a bound in short: «19.12» at 00:00, «15:00» on the slot's
// day, «чт 17.12, 12:00» otherwise.
func boundLabel(bound, slotStart time.Time, loc *time.Location) string {
	local := bound.In(loc)
	switch {
	case local.Hour() == 0 && local.Minute() == 0:
		return local.Format("02.01")
	case dayKey(bound, loc) == dayKey(slotStart, loc):
		return local.Format("15:04")
	}
	return timeLabel(bound, loc)
}

// timeLabel is t as «сб 19.12, 00:00».
func timeLabel(t time.Time, loc *time.Location) string {
	return dayLabel(t, loc) + ", " + t.In(loc).Format("15:04")
}

// planEndLabel is the plan's end as «сб 12.12, 19:00».
func planEndLabel(plan *domain.Plan, loc *time.Location) string {
	return timeLabel(plan.EndsAt, loc)
}

// buildDoneBanner is the banner of ?done={id}: nil for an unknown, pending or
// another user's block.
func buildDoneBanner(c *gin.Context, db gateways.DB, raw string, earlier bool, loc *time.Location) (*doneBanner, error) {
	ctx := c.Request.Context()
	userID := webui.CurrentUserID(c)
	blockID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil, nil
	}
	_, block, err := findBlock(ctx, db, userID, blockID)
	if errors.Is(err, errBlockNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !block.Done() {
		return nil, nil
	}
	point, err := db.GetProgress(ctx, *block.ProgressPointID, userID)
	if err != nil {
		return nil, err
	}
	banner := &doneBanner{Title: block.Title, Earlier: earlier}
	if point != nil {
		banner.Value = strconv.Itoa(point.Value)
		if point.Value > 0 {
			banner.Value = "+" + banner.Value
		}
		banner.Note = point.Note
	}
	if block.DoneAt != nil {
		banner.DoneAt = dayLabel(*block.DoneAt, loc) + ", " + block.DoneAt.In(loc).Format("15:04")
	}
	return banner, nil
}

// blockMeta is «activity · step · priority» for one block.
func blockMeta(b domain.PlanBlock) string {
	parts := []string{b.ActivityName}
	if b.StepName != nil {
		parts = append(parts, *b.StepName)
	}
	parts = append(parts, string(b.Priority))
	return strings.Join(parts, " · ")
}

type valueOption struct {
	Value    int
	Label    string
	Selected bool
}

// doneValueOptions are the value choices of «С комментарием», +1 selected.
func doneValueOptions() []valueOption {
	var options []valueOption
	for v := 2; v >= -2; v-- {
		label := strconv.Itoa(v)
		if v > 0 {
			label = "+" + label
		}
		options = append(options, valueOption{Value: v, Label: label, Selected: v == defaultDoneValue})
	}
	return options
}

type currentBlockData struct {
	ID       int64
	Title    string
	Meta     string
	Type     string
	Slot     string
	IdeaLine string
	Values   []valueOption
	// FromBlock marks the done form of the block page, which an error re-renders.
	FromBlock bool
}

// queueRow is one pending block in the plan page's lists.
type queueRow struct {
	ID       int64
	Title    string
	Activity string
	Type     string
	Priority string
	Slot     string
	Active   bool // the block's type is active: its type cell is highlighted
	CanRaise bool
	// PlanEnd, on the first block past the plan's end, is the «Конец плана»
	// row before it, e.g. «сб 12.12, 19:00».
	PlanEnd string
}

// doneBanner is the block just marked done, shown with ?done={id}.
type doneBanner struct {
	Title   string
	Value   string
	Note    string
	Earlier bool
	DoneAt  string
}

type planPageData struct {
	Error   string
	Banner  *doneBanner
	HasPlan bool
	Focus   string
	EndsAt  string
	Expired bool
	Current *currentBlockData
	AllDone bool
	Queue   []queueRow
	// ActiveNow names the active types, e.g. «quick 08:00–09:00», after
	// ActiveLabel: «Сейчас» for open windows, «Дальше» for the next one.
	ActiveLabel string
	ActiveNow   string
	Done        template.HTML
	Tiles       template.HTML

	DiaryActivityID int64
	ReturnTo        string
}

const doneFormSrc = `{{define "doneForm"}}<form method="POST" action="/web/plan/blocks/{{.ID}}/done">
{{if .FromBlock}}<input type="hidden" name="from" value="block">
{{end}}<label for="done-comment">Комментарий</label>
<textarea id="done-comment" name="comment" rows="3"></textarea>
<label for="done-value">Значение</label>
<select id="done-value" name="value">
{{range .Values}}<option value="{{.Value}}"{{if .Selected}} selected{{end}}>{{.Label}}</option>
{{end}}</select>
<button type="submit">Выполнено</button>
</form>{{end}}`

const planPageSrc = `{{if .Error}}<p style="color: var(--pico-del-color)">{{.Error}}</p>{{end}}
{{with .Banner}}<article>
<header><strong>✓ Выполнено: {{.Title}}</strong></header>
{{if .Earlier}}<p>уже было выполнено {{.DoneAt}}</p>
{{end}}<p>Значение: {{.Value}}</p>
<p style="white-space:pre-line">{{.Note}}</p>
</article>
{{end}}{{if .HasPlan}}<hgroup><h2>{{.Focus}}</h2><p>до {{.EndsAt}} · <a href="/web/plan/types">Типы блоков</a></p></hgroup>
{{if .Expired}}<article><strong>План истёк — подведи итоги и запланируй</strong></article>
{{end}}{{with .Current}}<article>
<header><strong>{{.Title}}</strong></header>
<p>{{.Meta}}</p>
{{if or .Type .Slot}}<p>{{if .Type}}Тип: {{.Type}}{{if .Slot}} · {{end}}{{end}}{{.Slot}}</p>
{{end}}{{if .IdeaLine}}<p><small>Идея: {{.IdeaLine}}</small></p>
{{end}}<form method="POST" action="/web/plan/blocks/{{.ID}}/done"><button type="submit">Выполнено</button></form>
<details>
<summary>С комментарием</summary>
{{template "doneForm" .}}
</details>
</article>
{{else}}{{if .AllDone}}<article>Все блоки сделаны</article>
{{end}}{{end}}{{if .Queue}}<h3>Очередь</h3>
{{if .ActiveNow}}<p>{{.ActiveLabel}}: <mark>{{.ActiveNow}}</mark></p>
{{end}}<table>
<thead><tr><th>Когда</th><th>Блок</th><th>Активность</th><th>Тип</th><th>Приоритет</th><th></th></tr></thead>
<tbody>
{{range .Queue}}{{if .PlanEnd}}<tr><td colspan="6"><strong>Конец плана {{.PlanEnd}}</strong></td></tr>
{{end}}<tr><td>{{.Slot}}</td><td>{{.Title}}</td><td>{{.Activity}}</td><td>{{if .Active}}<mark>{{.Type}}</mark>{{else}}{{.Type}}{{end}}</td><td>{{.Priority}}</td><td>{{if .CanRaise}}<form method="POST" action="/web/plan/blocks/{{.ID}}/raise" style="margin:0"><button type="submit" class="outline secondary" title="Сделать первым в своём типе" style="margin:0;padding:0.1rem 0.6rem">↑</button></form>{{end}}</td></tr>
{{end}}</tbody>
</table>
{{end}}{{if .Done}}<h3>Сделано</h3>
{{.Done}}
{{end}}{{else}}<p>Плана нет</p>
{{end}}{{if .Tiles}}<h3>Achievements</h3>
{{.Tiles}}
{{end}}{{if .DiaryActivityID}}<h3>Дневник</h3>
<form method="POST" action="/web/progress/browse/{{.DiaryActivityID}}/points">
<input type="hidden" name="value" value="1">
<input type="hidden" name="return_to" value="{{.ReturnTo}}">
<textarea name="note" rows="3" aria-label="Дневник" required></textarea>
<button type="submit">Записать</button>
</form>
{{end}}<h3>Идея</h3>
<form method="POST" action="/web/ideas">
<input type="hidden" name="return_to" value="{{.ReturnTo}}">
<textarea name="body" rows="3" aria-label="Идея" required></textarea>
<button type="submit">Сохранить идею</button>
</form>`

var planPageTemplate = template.Must(template.Must(template.New("planPage").Parse(doneFormSrc)).Parse(planPageSrc))

// PlanWebHandler renders GET /web/plan; ?done={id} (and &earlier=1) shows
// the banner of a block just marked done.
func PlanWebHandler(c *gin.Context) {
	renderPlanPage(c, "")
}

// donePagePath is the plan page with the banner of the block just marked.
func donePagePath(blockID int64, earlier bool) string {
	path := fmt.Sprintf("%s?done=%d", planPagePath, blockID)
	if earlier {
		path += "&earlier=1"
	}
	return path
}

// PlanBlockDoneWebHandler handles POST /web/plan/blocks/{id}/done: marks the
// block done from the optional comment and value (default +1) through the
// same path as mark_plan_block_done, then 303 to GET /web/plan?done={id}.
// Posted from the plan page and from the block page (from=block), which an
// error re-renders.
func PlanBlockDoneWebHandler(c *gin.Context) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}
	blockID, ok := blockIDParam(c)
	if !ok {
		return
	}
	renderError := func(msg string) {
		if c.PostForm("from") == "block" {
			renderBlockPage(c, blockID, msg)
			return
		}
		renderPlanPage(c, msg)
	}

	value := defaultDoneValue
	if raw := strings.TrimSpace(c.PostForm("value")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			renderError("value must be a number")
			return
		}
		value = v
	}

	_, _, err := markBlockDone(ctx, db, webui.CurrentUserID(c), blockID, value, c.PostForm("comment"))
	switch {
	case err == nil:
		c.Redirect(http.StatusSeeOther, donePagePath(blockID, false))
	case errors.Is(err, errBlockNotFound):
		c.String(http.StatusNotFound, "plan block not found")
	default:
		renderError(err.Error())
	}
}

// PlanBlockDoneLinkWebHandler handles GET /web/plan/blocks/{id}/done, the
// «Выполнено» link of a calendar event: marks a pending block done right
// away (+1, note = title), then 303 to GET /web/plan?done={id}. An already
// done block writes nothing and redirects with &earlier=1, so opening the
// link twice doesn't add a second point.
func PlanBlockDoneLinkWebHandler(c *gin.Context) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}
	blockID, ok := blockIDParam(c)
	if !ok {
		return
	}
	userID := webui.CurrentUserID(c)

	_, block, err := findBlock(ctx, db, userID, blockID)
	if !handleBlockError(c, err) {
		return
	}
	if block.Done() {
		c.Redirect(http.StatusSeeOther, donePagePath(blockID, true))
		return
	}

	_, _, err = markBlockDone(ctx, db, userID, blockID, defaultDoneValue, "")
	if !handleBlockError(c, err) {
		return
	}
	c.Redirect(http.StatusSeeOther, donePagePath(blockID, false))
}

// PlanBlockRaiseWebHandler handles POST /web/plan/blocks/{id}/raise: swaps
// the block with the first pending block of its type, then 303 to GET /web/plan.
func PlanBlockRaiseWebHandler(c *gin.Context) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}
	blockID, ok := blockIDParam(c)
	if !ok {
		return
	}

	err := raiseBlock(ctx, db, webui.CurrentUserID(c), blockID)
	if !handleBlockError(c, err) {
		return
	}
	c.Redirect(http.StatusSeeOther, planPagePath)
}

func blockIDParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.String(http.StatusNotFound, "plan block not found")
		return 0, false
	}
	return id, true
}

// handleBlockError writes the response for a failed block action: 404 for a
// missing or another user's block, the page with an inline error otherwise.
// It returns true when there was no error.
func handleBlockError(c *gin.Context, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, errBlockNotFound):
		c.String(http.StatusNotFound, "plan block not found")
	default:
		renderPlanPage(c, err.Error())
	}
	return false
}

func renderPlanPage(c *gin.Context, formError string) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}
	userID := webui.CurrentUserID(c)
	at := now()

	loc, err := location()
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load timezone: %v", err)
		return
	}

	plan, err := shownPlan(ctx, db, userID, at)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load plan: %v", err)
		return
	}
	diaryActivityID, err := profile.DiaryActivityID(ctx, db, userID)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load profile: %v", err)
		return
	}

	data := planPageData{Error: formError, DiaryActivityID: diaryActivityID, ReturnTo: planPagePath}
	if raw := c.Query("done"); raw != "" {
		banner, err := buildDoneBanner(c, db, raw, c.Query("earlier") == "1", loc)
		if err != nil {
			c.String(http.StatusInternalServerError, "Failed to load block: %v", err)
			return
		}
		data.Banner = banner
	}
	if plan != nil {
		if err := fillPlanData(c, db, plan, at, loc, &data); err != nil {
			c.String(http.StatusInternalServerError, "Failed to load plan: %v", err)
			return
		}
	}

	var b strings.Builder
	if err := planPageTemplate.Execute(&b, data); err != nil {
		c.String(http.StatusInternalServerError, "render error: %v", err)
		return
	}

	status := http.StatusOK
	if formError != "" {
		status = http.StatusBadRequest
	}
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Status(status)
	if err := webui.RenderPage(c.Writer, webui.PageData{
		Title:    "Plan",
		Nav:      planNav,
		UserName: c.GetString("user_name"),
		Content:  template.HTML(b.String()),
	}); err != nil {
		c.String(http.StatusInternalServerError, "render error: %v", err)
	}
}

// fillPlanData fills the plan sections of the page: the current block with
// its actions (open plan only), the queue, the done blocks and the
// achievements of the plan's activities.
func fillPlanData(c *gin.Context, db gateways.DB, plan *domain.Plan, at time.Time, loc *time.Location, data *planPageData) error {
	ctx := c.Request.Context()
	userID := webui.CurrentUserID(c)

	data.HasPlan = true
	data.Focus = plan.Focus
	data.EndsAt = dayLabel(plan.EndsAt, loc)
	data.Expired = expired(plan, at)

	current := CurrentBlock(plan, at)
	data.AllDone = !data.Expired && current == nil

	if current != nil {
		data.Current = &currentBlockData{
			ID:     current.ID,
			Title:  current.Title,
			Meta:   blockMeta(*current),
			Slot:   slotLabel(*current, loc),
			Values: doneValueOptions(),
		}
		if current.TypeName != nil {
			data.Current.Type = *current.TypeName
		}
		if current.IdeaID != nil {
			idea, err := db.GetIdea(ctx, *current.IdeaID, userID)
			if err != nil {
				return err
			}
			if idea != nil {
				data.Current.IdeaLine = firstLine(idea.Body)
			}
		}
	}

	// Every pending block of an open plan has a slot; one without (an expired
	// plan, or past the search horizon) goes last.
	var queue []domain.PlanBlock
	for _, b := range plan.Blocks {
		if !b.Done() && (current == nil || b.ID != current.ID) {
			queue = append(queue, b)
		}
	}
	sort.SliceStable(queue, func(i, j int) bool {
		a, b := queue[i].StartsAt, queue[j].StartsAt
		return a != nil && (b == nil || a.Before(*b))
	})

	var active []domain.PlanBlockType
	next := false
	if !data.Expired {
		var err error
		if active, next, err = activeTypes(ctx, db, userID, plan, at); err != nil {
			return err
		}
	}
	data.ActiveLabel = "Сейчас"
	if next {
		data.ActiveLabel = "Дальше"
	}
	var activeNames []string
	for _, t := range active {
		if t.ID == 0 {
			continue // the default type is left out of the line
		}
		name := t.Name + " "
		if next {
			if start, ok := NextWindowStart(plan, t, at, loc); ok {
				name += dayLabel(start, loc) + " "
			}
		}
		activeNames = append(activeNames, name+t.Schedule.WindowStart+"–"+t.Schedule.WindowEnd)
	}
	data.ActiveNow = strings.Join(activeNames, ", ")

	endShown := false
	for _, b := range queue {
		first := firstPendingOfType(plan, typeKey(b))
		isActiveType := isActive(active, typeKey(b))
		row := queueRow{
			ID:       b.ID,
			Title:    b.Title,
			Activity: b.ActivityName,
			Priority: string(b.Priority),
			Slot:     slotLabel(b, loc),
			Active:   isActiveType,
			CanRaise: isActiveType && !b.Bounded() && first != nil && first.ID != b.ID,
		}
		if b.TypeName != nil {
			row.Type = *b.TypeName
		}
		if !endShown && PastEnd(plan, b) {
			row.PlanEnd = planEndLabel(plan, loc)
			endShown = true
		}
		data.Queue = append(data.Queue, row)
	}

	var doneRows []webui.TableRow
	for _, b := range plan.Blocks {
		if b.Done() {
			doneAt := ""
			if b.DoneAt != nil {
				doneAt = dayLabel(*b.DoneAt, loc)
			}
			doneRows = append(doneRows, webui.TableRow{Cells: []string{b.Title, b.ActivityName, doneAt}})
		}
	}
	if len(doneRows) > 0 {
		data.Done = webui.RenderTable(webui.TableData{
			Columns: []webui.TableColumn{{Label: "Блок"}, {Label: "Активность"}, {Label: "Когда"}},
			Rows:    doneRows,
		})
	}

	activityIDs := planActivityIDs(plan)
	if len(activityIDs) > 0 {
		tiles, err := achievements.BuildAchievementTiles(ctx, db, userID, at, nil, activityIDs)
		if err != nil {
			return err
		}
		if len(tiles) > 0 {
			data.Tiles = webui.RenderAchievementTiles(webui.AchievementTilesData{Tiles: tiles})
		}
	}
	return nil
}

// planActivityIDs are the distinct activities of the plan's blocks.
func planActivityIDs(plan *domain.Plan) []int64 {
	seen := map[int64]bool{}
	var ids []int64
	for _, b := range plan.Blocks {
		if !seen[b.ActivityID] {
			seen[b.ActivityID] = true
			ids = append(ids, b.ActivityID)
		}
	}
	return ids
}

func firstLine(body string) string {
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if i := strings.Index(body, "\n"); i >= 0 {
		return strings.TrimSpace(body[:i])
	}
	return body
}

// remainingLabel is «vital: осталось 2 из 4» for one priority; empty when the
// plan has no blocks of it.
func remainingLabel(plan *domain.Plan, priority domain.PlanBlockPriority) string {
	total, left := 0, 0
	for _, b := range plan.Blocks {
		if b.Priority != priority {
			continue
		}
		total++
		if !b.Done() {
			left++
		}
	}
	if total == 0 {
		return ""
	}
	return fmt.Sprintf("%s: осталось %d из %d", priority, left, total)
}
