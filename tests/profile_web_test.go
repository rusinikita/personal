package tests

// Covers GET /web/profile and POST /web/profile from
// docs/functions/profile-spec.md.

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"personal/action/profile"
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
	return r
}

func (s *IntegrationTestSuite) TestProfileWeb() {
	ctx := s.Context()
	userID := s.createProfileUser(ctx)
	ownDoc := s.createDoc(ctx, "Own manifest doc")
	s.createDoc(s.otherUserContext(ctx), "Foreign manifest doc")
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
			"max_achievements":                        {"6"},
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
	})

	s.Run("POST saves and redirects 303", func() {
		w := post(validForm())
		s.Equal(http.StatusSeeOther, w.Code)
		s.Equal("/web/profile", w.Header().Get("Location"))

		stored := s.storedSettings(ctx)
		s.Equal("5", string(stored["max_active_activities"]))
		s.Equal(fmt.Sprint(ownDoc), string(stored["manifest_doc_id"]))
		s.NotContains(stored, "max_achievements")

		body := get().Body.String()
		s.Contains(body, `name="max_active_activities" value="5"`)
		s.Contains(body, fmt.Sprintf(`<option value="%d" selected>Own manifest doc</option>`, ownDoc))
	})

	s.Run("out-of-range value re-renders with an error and saves nothing", func() {
		before := s.storedSettings(ctx)
		form := validForm()
		form.Set("max_active_activities", "2")
		form.Set("max_achievements", "99")

		w := post(form)
		s.Equal(http.StatusBadRequest, w.Code)
		s.Contains(w.Body.String(), "max_achievements must be between 1 and 50")
		s.Contains(w.Body.String(), `name="max_achievements" value="99"`)
		s.Equal(before, s.storedSettings(ctx))
	})
}
