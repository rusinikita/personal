package planning

// GET /web/plan/blocks/{id}: the «Выполнено с заметкой» page a calendar event
// links to, with the comment and value form of «С комментарием».

import (
	"errors"
	"html/template"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"personal/action/webui"
	"personal/gateways"
)

type blockPageData struct {
	Error  string
	Title  string
	Meta   string
	Type   string
	Slot   string
	DoneAt string
	Ended  bool
	Form   *currentBlockData
}

const blockPageSrc = `{{if .Error}}<p style="color: var(--pico-del-color)">{{.Error}}</p>{{end}}
<article>
<header><strong>{{.Title}}</strong></header>
<p>{{.Meta}}</p>
{{if .Type}}<p>Тип: {{.Type}}{{if .Slot}} · {{.Slot}}{{end}}</p>
{{end}}{{if .DoneAt}}<p>✓ уже выполнено {{.DoneAt}}</p>
{{else if .Ended}}<p>План закончился, блок отметить нельзя</p>
{{end}}{{with .Form}}{{template "doneForm" .}}
{{end}}</article>
<p><a href="/web/plan">← План</a></p>`

var blockPageTemplate = template.Must(template.Must(template.New("blockPage").Parse(doneFormSrc)).Parse(blockPageSrc))

// PlanBlockPageWebHandler renders GET /web/plan/blocks/{id}.
func PlanBlockPageWebHandler(c *gin.Context) {
	blockID, ok := blockIDParam(c)
	if !ok {
		return
	}
	renderBlockPage(c, blockID, "")
}

func renderBlockPage(c *gin.Context, blockID int64, formError string) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}
	loc, err := location()
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load timezone: %v", err)
		return
	}

	plan, block, err := findBlock(ctx, db, webui.CurrentUserID(c), blockID)
	if errors.Is(err, errBlockNotFound) {
		c.String(http.StatusNotFound, "plan block not found")
		return
	}
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load block: %v", err)
		return
	}

	data := blockPageData{
		Error: formError,
		Title: block.Title,
		Meta:  blockMeta(*block),
		Slot:  slotLabel(*block, loc),
		Ended: expired(plan, now()),
	}
	if block.TypeName != nil {
		data.Type = *block.TypeName
	}
	switch {
	case block.Done():
		if block.DoneAt != nil {
			data.DoneAt = dayLabel(*block.DoneAt, loc) + ", " + block.DoneAt.In(loc).Format("15:04")
		} else {
			data.DoneAt = "—"
		}
	case !data.Ended:
		data.Form = &currentBlockData{ID: block.ID, Values: doneValueOptions(), FromBlock: true}
	}

	var b strings.Builder
	if err := blockPageTemplate.Execute(&b, data); err != nil {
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
		Title:    block.Title,
		Nav:      planNav,
		UserName: c.GetString("user_name"),
		Content:  template.HTML(b.String()),
	}); err != nil {
		c.String(http.StatusInternalServerError, "render error: %v", err)
	}
}
