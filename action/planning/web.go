// Package planning's tablet page: GET /web/plan shows the plan of the
// period with done / done with a comment / skip on the current block, the
// rest of the queue, achievements of the planned activities and quick diary
// and idea forms; POST /web/plan/blocks/{id}/done and /skip act on a block.
package planning

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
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
	IdeaLine string
	CanSkip  bool
	Values   []valueOption
}

type planPageData struct {
	Error   string
	HasPlan bool
	Focus   string
	EndsAt  string
	Expired bool
	Current *currentBlockData
	AllDone bool
	Queue   template.HTML
	Done    template.HTML
	Tiles   template.HTML

	DiaryActivityID int64
	ReturnTo        string
}

const planPageSrc = `{{if .Error}}<p style="color: var(--pico-del-color)">{{.Error}}</p>{{end}}
{{if .HasPlan}}<hgroup><h2>{{.Focus}}</h2><p>до {{.EndsAt}}</p></hgroup>
{{if .Expired}}<article><strong>План истёк — подведи итоги и запланируй</strong></article>
{{end}}{{with .Current}}<article>
<header><strong>{{.Title}}</strong></header>
<p>{{.Meta}}</p>
{{if .IdeaLine}}<p><small>Идея: {{.IdeaLine}}</small></p>
{{end}}<form method="POST" action="/web/plan/blocks/{{.ID}}/done"><button type="submit">Выполнено</button></form>
<details>
<summary>С комментарием</summary>
<form method="POST" action="/web/plan/blocks/{{.ID}}/done">
<label for="done-comment">Комментарий</label>
<textarea id="done-comment" name="comment" rows="3"></textarea>
<label for="done-value">Значение</label>
<select id="done-value" name="value">
{{range .Values}}<option value="{{.Value}}"{{if .Selected}} selected{{end}}>{{.Label}}</option>
{{end}}</select>
<button type="submit">Выполнено</button>
</form>
</details>
{{if .CanSkip}}<form method="POST" action="/web/plan/blocks/{{.ID}}/skip"><button type="submit" class="secondary">Пропустить</button></form>
{{end}}</article>
{{else}}{{if .AllDone}}<article>Все блоки сделаны</article>
{{end}}{{end}}{{if .Queue}}<h3>Очередь</h3>
{{.Queue}}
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

var planPageTemplate = template.Must(template.New("planPage").Parse(planPageSrc))

// PlanWebHandler renders GET /web/plan.
func PlanWebHandler(c *gin.Context) {
	renderPlanPage(c, "")
}

// PlanBlockDoneWebHandler handles POST /web/plan/blocks/{id}/done: marks the
// block done from the optional comment and value (default +1) through the
// same path as mark_plan_block_done, then 303 to GET /web/plan.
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

	value := defaultDoneValue
	if raw := strings.TrimSpace(c.PostForm("value")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			renderPlanPage(c, "value must be a number")
			return
		}
		value = v
	}

	_, _, err := markBlockDone(ctx, db, webui.CurrentUserID(c), blockID, value, c.PostForm("comment"))
	if !handleBlockError(c, err) {
		return
	}
	c.Redirect(http.StatusSeeOther, planPagePath)
}

// PlanBlockSkipWebHandler handles POST /web/plan/blocks/{id}/skip: swaps the
// block with the next pending one, then 303 to GET /web/plan.
func PlanBlockSkipWebHandler(c *gin.Context) {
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

	err := skipBlock(ctx, db, webui.CurrentUserID(c), blockID)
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

	loc, err := time.LoadLocation(displayTimezone)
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

	var current *domain.PlanBlock
	if !data.Expired {
		current = currentBlock(plan)
		data.AllDone = current == nil
	}

	var pending []domain.PlanBlock
	for _, b := range plan.Blocks {
		if !b.Done() && (current == nil || b.ID != current.ID) {
			pending = append(pending, b)
		}
	}

	if current != nil {
		data.Current = &currentBlockData{
			ID:      current.ID,
			Title:   current.Title,
			Meta:    blockMeta(*current),
			CanSkip: len(pending) > 0,
			Values:  doneValueOptions(),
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

	if len(pending) > 0 {
		rows := make([]webui.TableRow, len(pending))
		for i, b := range pending {
			rows[i] = webui.TableRow{Cells: []string{b.Title, b.ActivityName, string(b.Priority)}}
		}
		data.Queue = webui.RenderTable(webui.TableData{
			Columns: []webui.TableColumn{{Label: "Блок"}, {Label: "Активность"}, {Label: "Приоритет"}},
			Rows:    rows,
		})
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
