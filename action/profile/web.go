// Package profile's web page: GET /web/profile shows the settings form,
// POST /web/profile saves it through the same path as edit_profile.
package profile

import (
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"personal/action/webui"
	"personal/gateways"
)

type docOption struct {
	ID       int64
	Title    string
	Selected bool
}

// settingField is one form row: a number input for an int setting, a
// select of the user's documents for a doc setting.
type settingField struct {
	Key         string
	Description string
	IsDoc       bool
	Value       string
	Default     int64
	Min         int64
	Max         int64
	Docs        []docOption
}

type profileFormData struct {
	Name   string
	Fields []settingField
	Error  string
}

const profileFormSrc = `<p>Logged in as <strong>{{.Name}}</strong></p>
{{if .Error}}<p style="color: var(--pico-del-color)">{{.Error}}</p>{{end}}
<form method="POST" action="/web/profile">
{{range .Fields}}<label for="setting-{{.Key}}">{{.Description}}
{{if .IsDoc}}<select id="setting-{{.Key}}" name="{{.Key}}">
<option value="0"{{if eq .Value "0"}} selected{{end}}>none</option>
{{range .Docs}}<option value="{{.ID}}"{{if .Selected}} selected{{end}}>{{.Title}}</option>
{{end}}</select>
{{else}}<input type="number" id="setting-{{.Key}}" name="{{.Key}}" value="{{.Value}}" min="{{.Min}}" max="{{.Max}}" required>
<small>Default: {{.Default}}</small>
{{end}}</label>
{{end}}<button type="submit">Save</button>
</form>`

var profileFormTemplate = template.Must(template.New("profileForm").Parse(profileFormSrc))

// ProfileWebHandler renders GET /web/profile.
func ProfileWebHandler(c *gin.Context) {
	renderProfilePage(c, nil, "")
}

// SaveProfileWebHandler handles POST /web/profile: saves every setting of
// the form, then 303 back to GET /web/profile; an invalid value re-renders
// the page with an inline error and saves nothing.
func SaveProfileWebHandler(c *gin.Context) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}

	posted := map[string]string{}
	settings := map[string]int64{}
	var parseErr error
	for _, s := range Settings {
		raw, ok := c.GetPostForm(s.Key)
		if !ok {
			continue
		}
		posted[s.Key] = raw
		value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil && parseErr == nil {
			parseErr = fmt.Errorf("%s must be an integer", s.Key)
		}
		settings[s.Key] = value
	}
	if parseErr != nil {
		renderProfilePage(c, posted, parseErr.Error())
		return
	}

	if _, err := editProfile(ctx, db, webui.CurrentUserID(c), settings); err != nil {
		renderProfilePage(c, posted, err.Error())
		return
	}

	c.Redirect(http.StatusSeeOther, "/web/profile")
}

// renderProfilePage shows the stored settings, or the posted values when
// re-rendering after an error.
func renderProfilePage(c *gin.Context, posted map[string]string, formError string) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}
	userID := webui.CurrentUserID(c)

	profile, err := getProfile(ctx, db, userID)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load profile: %v", err)
		return
	}
	docs, err := db.ListDocs(ctx, userID)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load documents: %v", err)
		return
	}

	data := profileFormData{Name: profile.Name, Error: formError}
	for _, sv := range profile.Settings {
		s, _ := findSetting(sv.Key)
		field := settingField{
			Key:         s.Key,
			Description: s.Description,
			IsDoc:       s.Kind == SettingDoc,
			Value:       strconv.FormatInt(sv.Value, 10),
			Default:     s.Default,
			Min:         s.Min,
			Max:         s.Max,
		}
		if raw, ok := posted[s.Key]; ok {
			field.Value = raw
		}
		if field.IsDoc {
			for _, doc := range docs {
				field.Docs = append(field.Docs, docOption{ID: doc.ID, Title: doc.Title, Selected: strconv.FormatInt(doc.ID, 10) == field.Value})
			}
		}
		data.Fields = append(data.Fields, field)
	}

	var b strings.Builder
	if err := profileFormTemplate.Execute(&b, data); err != nil {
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
		Title:    "Profile",
		Nav:      webui.BuildNav(""),
		UserName: c.GetString("user_name"),
		Content:  template.HTML(b.String()),
	}); err != nil {
		c.String(http.StatusInternalServerError, "render error: %v", err)
	}
}
