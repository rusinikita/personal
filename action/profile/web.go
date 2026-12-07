// Package profile's web page: GET /web/profile shows the settings form and
// the screen links, POST /web/profile saves the form through the same path
// as edit_profile, POST /web/profile/screen-key replaces the screen key.
package profile

import (
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"personal/action/auth"
	"personal/action/webui"
	"personal/gateways"
)

type docOption struct {
	ID       int64
	Title    string
	Selected bool
}

type activityOption struct {
	ID       int64
	Name     string
	Selected bool
}

// settingField is one form row: a number input for an int setting, a
// select of the user's documents for a doc setting, a select of the user's
// active activities for an activity setting, a multi-select of them for an
// activities setting.
type settingField struct {
	Key          string
	Description  string
	IsDoc        bool
	IsActivity   bool
	IsActivities bool
	Value        string
	Default      int64
	Min          int64
	Max          int64
	Docs         []docOption
	Activities   []activityOption
}

type profileFormData struct {
	Name        string
	Fields      []settingField
	Error       string
	ScreenLinks []string
	BlockTypes  int
}

const profileFormSrc = `<p>Logged in as <strong>{{.Name}}</strong></p>
{{if .Error}}<p style="color: var(--pico-del-color)">{{.Error}}</p>{{end}}
<form method="POST" action="/web/profile">
{{range .Fields}}<label for="setting-{{.Key}}">{{.Description}}
{{if .IsDoc}}<select id="setting-{{.Key}}" name="{{.Key}}">
<option value="0"{{if eq .Value "0"}} selected{{end}}>none</option>
{{range .Docs}}<option value="{{.ID}}"{{if .Selected}} selected{{end}}>{{.Title}}</option>
{{end}}</select>
{{else if .IsActivity}}<select id="setting-{{.Key}}" name="{{.Key}}">
<option value="0"{{if eq .Value "0"}} selected{{end}}>none</option>
{{range .Activities}}<option value="{{.ID}}"{{if .Selected}} selected{{end}}>{{.Name}}</option>
{{end}}</select>
{{else if .IsActivities}}<select id="setting-{{.Key}}" name="{{.Key}}" multiple>
{{range .Activities}}<option value="{{.ID}}"{{if .Selected}} selected{{end}}>{{.Name}}</option>
{{end}}</select>
{{else}}<input type="number" id="setting-{{.Key}}" name="{{.Key}}" value="{{.Value}}" min="{{.Min}}" max="{{.Max}}" required>
<small>Default: {{.Default}}</small>
{{end}}</label>
{{end}}<button type="submit">Save</button>
</form>
<h2>Ссылки для экранов</h2>
<form method="POST" action="/web/profile/screen-key">
{{if .ScreenLinks}}<ul>
{{range .ScreenLinks}}<li><a href="{{.}}">{{.}}</a></li>
{{end}}</ul>
<p><small>Ссылку на feed.ics добавь в Google Calendar или macOS Calendar как подписку по URL: там появятся блоки плана.</small></p>
<p><small>Новый ключ заменит текущий: старые ссылки перестанут работать.</small></p>
<button type="submit">Новый ключ</button>
{{else}}<button type="submit">Создать ссылки</button>
{{end}}</form>
<h2>Типы блоков</h2>
<p>Типов: {{.BlockTypes}} · <a href="/web/plan/types">Типы блоков</a></p>`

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

	posted := map[string][]string{}
	settings := map[string]settingEdit{}
	var parseErr error
	for _, s := range Settings {
		if s.Kind == SettingActivities {
			// Nothing selected in a multi-select posts no key: that clears the list.
			raws := c.PostFormArray(s.Key)
			posted[s.Key] = raws
			edit := settingEdit{IDs: []int64{}}
			for _, raw := range raws {
				id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
				if err != nil && parseErr == nil {
					parseErr = fmt.Errorf("%s must be activity ids", s.Key)
				}
				edit.IDs = append(edit.IDs, id)
			}
			settings[s.Key] = edit
			continue
		}
		raw, ok := c.GetPostForm(s.Key)
		if !ok {
			continue
		}
		posted[s.Key] = []string{raw}
		value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil && parseErr == nil {
			parseErr = fmt.Errorf("%s must be an integer", s.Key)
		}
		settings[s.Key] = settingEdit{Int: value}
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

// NewScreenKeyWebHandler handles POST /web/profile/screen-key: replaces the
// user's screen key with a new one, then 303 back to GET /web/profile.
func NewScreenKeyWebHandler(c *gin.Context) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}
	if _, err := auth.NewScreenKey(ctx, db, webui.CurrentUserID(c)); err != nil {
		c.String(http.StatusInternalServerError, "Failed to make screen key: %v", err)
		return
	}
	c.Redirect(http.StatusSeeOther, "/web/profile")
}

// renderProfilePage shows the stored settings, or the posted values when
// re-rendering after an error.
func renderProfilePage(c *gin.Context, posted map[string][]string, formError string) {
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

	activeActivities, err := ActiveActivities(ctx, db, userID)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load activities: %v", err)
		return
	}

	blockTypes, err := db.ListPlanBlockTypes(ctx, userID)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load block types: %v", err)
		return
	}

	data := profileFormData{Name: profile.Name, Error: formError, BlockTypes: len(blockTypes)}
	screenKey, err := db.GetUserKey(ctx, userID)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load screen key: %v", err)
		return
	}
	if screenKey != nil {
		encoded, err := auth.EncodeScreenKey(*screenKey)
		if err != nil {
			c.String(http.StatusInternalServerError, "Failed to encode screen key: %v", err)
			return
		}
		for _, page := range auth.ScreenPages {
			data.ScreenLinks = append(data.ScreenLinks, auth.BaseAuthURL+page+"?key="+encoded)
		}
	}
	for _, sv := range profile.Settings {
		s, _ := findSetting(sv.Key)
		field := settingField{
			Key:          s.Key,
			Description:  s.Description,
			IsDoc:        s.Kind == SettingDoc,
			IsActivity:   s.Kind == SettingOneActivity,
			IsActivities: s.Kind == SettingActivities,
			Value:        strconv.FormatInt(sv.Value, 10),
			Default:      s.Default,
			Min:          s.Min,
			Max:          s.Max,
		}
		if raws, ok := posted[s.Key]; ok && !field.IsActivities {
			field.Value = raws[0]
		}
		if field.IsActivities {
			selected := map[string]bool{}
			for _, a := range sv.Activities {
				selected[strconv.FormatInt(a.ID, 10)] = true
			}
			if raws, ok := posted[s.Key]; ok {
				selected = map[string]bool{}
				for _, raw := range raws {
					selected[raw] = true
				}
			}
			for _, a := range activeActivities {
				field.Activities = append(field.Activities, activityOption{ID: a.ID, Name: a.Name, Selected: selected[strconv.FormatInt(a.ID, 10)]})
			}
		}
		if field.IsActivity {
			for _, a := range activeActivities {
				field.Activities = append(field.Activities, activityOption{ID: a.ID, Name: a.Name, Selected: strconv.FormatInt(a.ID, 10) == field.Value})
			}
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
