package tests

// Covers GET /web/profile and POST /web/profile from
// docs/functions/profile-spec.md.

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"personal/action/profile"
	"personal/domain"
	"personal/gateways"
)

func (s *IntegrationTestSuite) profileRouter(ctx context.Context) *gin.Engine {
	userID := gateways.UserIDFromContext(ctx)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		reqCtx := gateways.WithDB(c.Request.Context(), s.Repo())
		reqCtx = gateways.WithUserID(reqCtx, userID)
		c.Request = c.Request.WithContext(reqCtx)
		c.Next()
	})
	r.GET("/web/profile", profile.ProfileWebHandler)
	r.POST("/web/profile", profile.SaveProfileWebHandler)
	r.POST("/web/profile/screen-key", profile.NewScreenKeyWebHandler)
	return r
}

// screenLinkKey returns the ?key= value of the /web/plan/eink link on the profile page.
func screenLinkKey(body string) string {
	m := regexp.MustCompile(`href="[^"]*/web/plan/eink\?key=([0-9A-Za-z]+)"`).FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	return m[1]
}

func (s *IntegrationTestSuite) TestProfileWeb_ScreenKey() {
	ctx := s.Context()
	s.createProfileUser(ctx)
	other := s.otherUserContext(ctx)
	otherKey := s.screenKey(other)
	r := s.profileRouter(ctx)
	screens := s.screenRouter()
	s.createPlan(ctx, "Мой фокус", time.Now().AddDate(0, 0, 7).Format(time.RFC3339),
		planBlock(s.planActivity(ctx, "Греческий"), "Карточки", "vital"))

	get := func() string {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/web/profile", nil))
		s.Require().Equal(http.StatusOK, w.Code)
		return w.Body.String()
	}
	newKey := func() {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/web/profile/screen-key", nil))
		s.Require().Equal(http.StatusSeeOther, w.Code)
		s.Equal("/web/profile", w.Header().Get("Location"))
	}

	s.Run("no key: only the create button, no links", func() {
		body := get()
		s.Contains(body, "Создать ссылки")
		s.NotContains(body, "?key=")
	})

	var firstKey string
	s.Run("create: four links (three screen pages and the feed) with a key that opens the plan screen", func() {
		newKey()
		body := get()
		s.Contains(body, "Новый ключ")
		s.Contains(body, "подписку по URL")
		for _, page := range []string{"/web/plan/eink?key=", "/web/progress?key=", "/web/plan/feed.ics?key="} {
			s.Contains(body, page)
		}
		firstKey = screenLinkKey(body)
		s.Require().NotEmpty(firstKey)
		w := serve(screens, http.MethodGet, "/web/plan/eink?key="+firstKey, nil)
		s.Equal(http.StatusOK, w.Code)
		s.Contains(w.Body.String(), "Мой фокус")
	})

	s.Run("new key: the old link gets 401, one row, the other user's key untouched", func() {
		newKey()
		second := screenLinkKey(get())
		s.Require().NotEmpty(second)
		s.NotEqual(firstKey, second)
		s.Equal(http.StatusUnauthorized, serve(screens, http.MethodGet, "/web/plan/eink?key="+firstKey, nil).Code)
		s.Equal(http.StatusOK, serve(screens, http.MethodGet, "/web/plan/eink?key="+second, nil).Code)
		s.assertOneUserKey(ctx)
		s.Equal(http.StatusOK, serve(screens, http.MethodGet, "/web/plan/eink?key="+otherKey, nil).Code)
	})
}

func (s *IntegrationTestSuite) TestProfileWeb() {
	ctx := s.Context()
	userID := s.createProfileUser(ctx)
	ownDoc := s.createDoc(ctx, "Own manifest doc")
	s.createDoc(s.otherUserContext(ctx), "Foreign manifest doc")
	past := time.Now().AddDate(0, 0, -1)
	journal := s.seedActivity(ctx, "Journal", domain.ProgressTypeHabitProgress, domain.ActivityStatusActive, past)
	s.seedActivity(ctx, "Paused hobby", domain.ProgressTypeHabitProgress, domain.ActivityStatusPaused, past)
	s.seedActivity(s.otherUserContext(ctx), "Foreign activity", domain.ProgressTypeHabitProgress, domain.ActivityStatusActive, past)
	r := s.profileRouter(ctx)

	get := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/web/profile", nil))
		return w
	}
	post := func(form url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/web/profile", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	validForm := func() url.Values {
		return url.Values{
			"manifest_doc_id":                         {fmt.Sprint(ownDoc)},
			"max_active_activities":                   {"5"},
			"max_active_activities_per_progress_type": {"3"},
		}
	}

	s.Run("GET shows settings with defaults and only the user's documents", func() {
		w := get()
		s.Equal(http.StatusOK, w.Code)
		body := w.Body.String()
		s.Contains(body, fmt.Sprintf("user-%d", userID))
		s.Contains(body, `name="max_active_activities" value="6"`)
		s.Contains(body, "Default: 6")
		s.Contains(body, "Own manifest doc")
		s.NotContains(body, "Foreign manifest doc")
		s.Contains(body, `name="limit_exempt_activity_ids" multiple`)
		s.Contains(body, fmt.Sprintf(`<option value="%d">Journal</option>`, journal))
		s.NotContains(body, "Paused hobby")
		s.NotContains(body, "Foreign activity")
	})

	s.Run("«Типы блоков» shows the type count and links to the types page", func() {
		s.Contains(get().Body.String(), `<p>Типов: 0 · <a href="/web/plan/types">Типы блоков</a></p>`)
		s.blockType(ctx, "quick", allDaySchedule())
		s.blockType(s.otherUserContext(ctx), "чужой", allDaySchedule())
		s.Contains(get().Body.String(), `<p>Типов: 1 · <a href="/web/plan/types">Типы блоков</a></p>`)
	})

	s.Run("POST saves and redirects 303", func() {
		w := post(validForm())
		s.Equal(http.StatusSeeOther, w.Code)
		s.Equal("/web/profile", w.Header().Get("Location"))

		stored := s.storedSettings(ctx)
		s.Equal("5", string(stored["max_active_activities"]))
		s.Equal(fmt.Sprint(ownDoc), string(stored["manifest_doc_id"]))
		s.NotContains(stored, "max_active_activities_per_progress_type")

		body := get().Body.String()
		s.Contains(body, `name="max_active_activities" value="5"`)
		s.Contains(body, fmt.Sprintf(`<option value="%d" selected>Own manifest doc</option>`, ownDoc))
	})

	s.Run("POST saves the exemption selection, and clears it when nothing is selected", func() {
		form := validForm()
		form.Set("limit_exempt_activity_ids", fmt.Sprint(journal))
		s.Equal(http.StatusSeeOther, post(form).Code)
		s.Equal(fmt.Sprintf("[%d]", journal), string(s.storedSettings(ctx)["limit_exempt_activity_ids"]))
		s.Contains(get().Body.String(), fmt.Sprintf(`<option value="%d" selected>Journal</option>`, journal))

		s.Equal(http.StatusSeeOther, post(validForm()).Code)
		s.NotContains(s.storedSettings(ctx), "limit_exempt_activity_ids")
	})

	s.Run("out-of-range value re-renders with an error and saves nothing", func() {
		before := s.storedSettings(ctx)
		form := validForm()
		form.Set("max_active_activities", "2")
		form.Set("max_active_activities_per_progress_type", "99")

		w := post(form)
		s.Equal(http.StatusBadRequest, w.Code)
		s.Contains(w.Body.String(), "max_active_activities_per_progress_type must be between 1 and 50")
		s.Contains(w.Body.String(), `name="max_active_activities_per_progress_type" value="99"`)
		s.Equal(before, s.storedSettings(ctx))
	})
}
