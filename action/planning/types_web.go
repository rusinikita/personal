package planning

// GET /web/plan/types: the block types page, linked from the plan page and
// the profile page; its forms create, save and delete a type through the
// same path as the block type MCP tools.

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"personal/action/webui"
	"personal/domain"
	"personal/gateways"
)

const typesPagePath = "/web/plan/types"

// weekdayLabels are ISO weekdays 1..7 in Russian.
var weekdayLabels = [...]string{"пн", "вт", "ср", "чт", "пт", "сб", "вс"}

type dayBox struct {
	Value   int
	Label   string
	Checked bool
}

// typeForm is one block type's form; ID 0 is the form of a new type.
type typeForm struct {
	ID        int64
	Name      string
	Duration  string
	Days      []dayBox
	Start     string
	End       string
	MaxPerDay string
	Pending   int
	Error     string
}

type typesPageData struct {
	Types []typeForm
	New   typeForm
}

const typesPageSrc = `{{define "typeFields"}}{{if .Error}}<p style="color: var(--pico-del-color)">{{.Error}}</p>
{{end}}<label>Название
<input type="text" name="name" value="{{.Name}}" required>
</label>
<label>Длительность блока, минут
<input type="number" name="duration_minutes" value="{{.Duration}}" min="5" max="480" required>
</label>
<fieldset>
<legend>Дни</legend>
{{range .Days}}<label><input type="checkbox" name="weekdays" value="{{.Value}}"{{if .Checked}} checked{{end}}> {{.Label}}</label>
{{end}}</fieldset>
<div class="grid">
<label>С
<input type="time" name="window_start" value="{{.Start}}" required>
</label>
<label>До
<input type="time" name="window_end" value="{{.End}}" required>
</label>
<label>Не больше в день
<input type="number" name="max_per_day" value="{{.MaxPerDay}}" min="1" placeholder="без лимита">
</label>
</div>{{end}}<p><a href="/web/plan">← План</a></p>
{{range .Types}}<article>
<header><strong>{{.Name}}</strong> · в открытом плане: {{.Pending}}</header>
<form method="POST" action="/web/plan/types/{{.ID}}">
{{template "typeFields" .}}
<button type="submit">Сохранить</button>
</form>
<form method="POST" action="/web/plan/types/{{.ID}}/delete">
<button type="submit" class="outline secondary">Удалить</button>
</form>
</article>
{{end}}<article>
<header><strong>Новый тип</strong></header>
<form method="POST" action="/web/plan/types">
{{template "typeFields" .New}}
<button type="submit">Создать</button>
</form>
</article>`

var typesPageTemplate = template.Must(template.New("typesPage").Parse(typesPageSrc))

func dayBoxes(checked []int) []dayBox {
	set := map[int]bool{}
	for _, d := range checked {
		set[d] = true
	}
	boxes := make([]dayBox, 7)
	for i := range boxes {
		boxes[i] = dayBox{Value: i + 1, Label: weekdayLabels[i], Checked: set[i+1]}
	}
	return boxes
}

func formFromType(t BlockTypeResult) typeForm {
	f := typeForm{
		ID:       t.ID,
		Name:     t.Name,
		Duration: strconv.Itoa(t.Schedule.DurationMinutes),
		Days:     dayBoxes(t.Schedule.Weekdays),
		Start:    t.Schedule.WindowStart,
		End:      t.Schedule.WindowEnd,
		Pending:  t.PendingBlocks,
	}
	if t.Schedule.MaxPerDay != nil {
		f.MaxPerDay = strconv.Itoa(*t.Schedule.MaxPerDay)
	}
	return f
}

// postedType reads a type form: its name and schedule, and the form as
// posted for a re-render.
func postedType(c *gin.Context, id int64) (string, domain.PlanBlockSchedule, typeForm, error) {
	form := typeForm{
		ID:        id,
		Name:      c.PostForm("name"),
		Duration:  strings.TrimSpace(c.PostForm("duration_minutes")),
		Start:     strings.TrimSpace(c.PostForm("window_start")),
		End:       strings.TrimSpace(c.PostForm("window_end")),
		MaxPerDay: strings.TrimSpace(c.PostForm("max_per_day")),
	}
	var schedule domain.PlanBlockSchedule
	var parseErr error
	for _, raw := range c.PostFormArray("weekdays") {
		d, err := strconv.Atoi(raw)
		if err != nil {
			parseErr = fmt.Errorf("invalid weekday %q", raw)
			continue
		}
		schedule.Weekdays = append(schedule.Weekdays, d)
	}
	form.Days = dayBoxes(schedule.Weekdays)

	duration, err := strconv.Atoi(form.Duration)
	if err != nil {
		parseErr = fmt.Errorf("duration_minutes must be a number")
	}
	schedule.DurationMinutes = duration
	schedule.WindowStart = form.Start
	schedule.WindowEnd = form.End
	if form.MaxPerDay != "" {
		limit, err := strconv.Atoi(form.MaxPerDay)
		if err != nil {
			parseErr = fmt.Errorf("max_per_day must be a number or empty")
		}
		schedule.MaxPerDay = &limit
	}
	return form.Name, schedule, form, parseErr
}

// PlanTypesWebHandler renders GET /web/plan/types.
func PlanTypesWebHandler(c *gin.Context) {
	renderTypesPage(c, nil)
}

// CreatePlanTypeWebHandler handles POST /web/plan/types.
func CreatePlanTypeWebHandler(c *gin.Context) {
	db := typesDB(c)
	if db == nil {
		return
	}
	name, schedule, form, err := postedType(c, 0)
	if err == nil {
		_, err = createBlockType(c.Request.Context(), db, webui.CurrentUserID(c), name, schedule)
	}
	finishTypeForm(c, form, err)
}

// SavePlanTypeWebHandler handles POST /web/plan/types/{id}: saves every field
// of the form; an empty limit clears it.
func SavePlanTypeWebHandler(c *gin.Context) {
	db := typesDB(c)
	if db == nil {
		return
	}
	typeID, ok := typeIDParam(c)
	if !ok {
		return
	}
	name, schedule, form, err := postedType(c, typeID)
	if err == nil {
		_, err = updateBlockType(c.Request.Context(), db, webui.CurrentUserID(c), typeID, &name, &schedule)
	}
	finishTypeForm(c, form, err)
}

// DeletePlanTypeWebHandler handles POST /web/plan/types/{id}/delete.
func DeletePlanTypeWebHandler(c *gin.Context) {
	db := typesDB(c)
	if db == nil {
		return
	}
	typeID, ok := typeIDParam(c)
	if !ok {
		return
	}
	err := deleteBlockType(c.Request.Context(), db, webui.CurrentUserID(c), typeID)
	finishTypeForm(c, typeForm{ID: typeID}, err)
}

func typesDB(c *gin.Context) gateways.DB {
	db := gateways.DBFromContext(c.Request.Context())
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
	}
	return db
}

func typeIDParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.String(http.StatusNotFound, "block type not found")
		return 0, false
	}
	return id, true
}

// finishTypeForm redirects back to the page on success, answers 404 for a
// missing or another user's type and re-renders the page with the error next
// to the failed form otherwise.
func finishTypeForm(c *gin.Context, form typeForm, err error) {
	switch {
	case err == nil:
		c.Redirect(http.StatusSeeOther, typesPagePath)
	case errors.Is(err, errBlockTypeNotFound):
		c.String(http.StatusNotFound, "block type not found")
	default:
		form.Error = err.Error()
		renderTypesPage(c, &form)
	}
}

// renderTypesPage shows the stored types; failed, when set, replaces the
// form it belongs to with its posted values and error.
func renderTypesPage(c *gin.Context, failed *typeForm) {
	ctx := c.Request.Context()
	db := typesDB(c)
	if db == nil {
		return
	}

	types, err := listBlockTypes(ctx, db, webui.CurrentUserID(c))
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load block types: %v", err)
		return
	}

	data := typesPageData{New: typeForm{Days: dayBoxes(nil)}}
	for _, t := range types {
		form := formFromType(t)
		if failed != nil && failed.ID == t.ID {
			if failed.Days != nil {
				failed.Pending = t.PendingBlocks
				form = *failed
			} else {
				form.Error = failed.Error // delete: keep the stored values
			}
		}
		data.Types = append(data.Types, form)
	}
	if failed != nil && failed.ID == 0 {
		data.New = *failed
	}

	var b strings.Builder
	if err := typesPageTemplate.Execute(&b, data); err != nil {
		c.String(http.StatusInternalServerError, "render error: %v", err)
		return
	}

	status := http.StatusOK
	if failed != nil {
		status = http.StatusBadRequest
	}
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Status(status)
	if err := webui.RenderPage(c.Writer, webui.PageData{
		Title:    "Типы блоков",
		Nav:      planNav,
		UserName: c.GetString("user_name"),
		Content:  template.HTML(b.String()),
	}); err != nil {
		c.String(http.StatusInternalServerError, "render error: %v", err)
	}
}
