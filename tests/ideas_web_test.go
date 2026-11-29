package tests

// Covers GET /web/ideas, POST /web/ideas, GET /web/ideas/spike,
// GET /web/ideas/search and the edit page (GET, POST /web/ideas/{id},
// POST /web/ideas/{id}/drop) from
// docs/functions/ideas-spec.md.

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"personal/action/ideas"
	"personal/domain"
	"personal/gateways"
)

func (s *IntegrationTestSuite) ideasRouter(ctx context.Context) *gin.Engine {
	userID := gateways.UserIDFromContext(ctx)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		reqCtx := gateways.WithDB(c.Request.Context(), s.Repo())
		reqCtx = gateways.WithUserID(reqCtx, userID)
		c.Request = c.Request.WithContext(reqCtx)
		c.Next()
	})
	r.GET("/web/ideas", ideas.IdeasWebHandler)
	r.POST("/web/ideas", ideas.CreateIdeaWebHandler)
	r.GET("/web/ideas/spike", ideas.SpikeIdeasWebHandler)
	r.GET("/web/ideas/search", ideas.SearchIdeasWebHandler)
	r.GET("/web/ideas/:id", ideas.EditIdeaWebHandler)
	r.POST("/web/ideas/:id", ideas.SaveIdeaWebHandler)
	r.POST("/web/ideas/:id/drop", ideas.DropIdeaWebHandler)
	return r
}

func (s *IntegrationTestSuite) postIdea(r *gin.Engine, body string) *httptest.ResponseRecorder {
	form := url.Values{"body": {body}}
	req := httptest.NewRequest(http.MethodPost, "/web/ideas", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func (s *IntegrationTestSuite) getIdeasPage(r *gin.Engine, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func (s *IntegrationTestSuite) TestIdeasWeb() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	now := time.Now()
	r := s.ideasRouter(ctx)

	s.Run("GET shows inbox ideas as cards, newest first", func() {
		s.createIdea(ctx, "older inbox thought", now.Add(-4*time.Hour))
		newer := s.createIdea(ctx, "newer inbox thought", now.Add(-3*time.Hour))
		someday := s.createIdea(ctx, "someday thought", now.Add(-2*time.Hour))
		s.setIdeaStatus(ctx, someday, domain.IdeaStatusSomeday)
		spike := s.createIdea(ctx, "spike thought", now.Add(-time.Hour))
		s.setIdeaStatus(ctx, spike, domain.IdeaStatusSpike)
		dropped := s.createIdea(ctx, "dropped thought", now)
		s.resolveIdea(ctx, dropped, domain.IdeaResolutionDropped, now)

		duplicate := s.createIdea(ctx, "newer inbox thought again", now)
		_, _, err := ideas.ResolveIdea(ctx, nil, ideas.ResolveIdeaInput{IdeaID: duplicate, Resolution: "merged", MergedIntoID: &newer})
		require.NoError(s.T(), err)

		w := s.getIdeasPage(r, "/web/ideas")

		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()
		assert.Contains(s.T(), html, `action="/web/ideas"`)
		assert.Contains(s.T(), html, `href="/web/ideas/spike"`)
		assert.Contains(s.T(), html, `href="/web/ideas/search"`)
		assert.Contains(s.T(), html, `<div class="grid">`)

		newerIdx := strings.Index(html, "<p>newer inbox thought</p>")
		olderIdx := strings.Index(html, "<p>older inbox thought</p>")
		require.Greater(s.T(), newerIdx, -1)
		require.Greater(s.T(), olderIdx, newerIdx)
		assert.Contains(s.T(), html, "<span>×2</span><span>"+now.Add(-3*time.Hour).Format("2006-01-02")+"</span></footer>")

		assert.NotContains(s.T(), html, "someday thought")
		assert.NotContains(s.T(), html, "spike thought")
		assert.NotContains(s.T(), html, "dropped thought")
		assert.NotContains(s.T(), html, "inbox thought again")
	})

	s.Run("POST creates an idea and redirects", func() {
		w := s.postIdea(r, "captured from web")

		assert.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), "/web/ideas", w.Header().Get("Location"))

		found, err := s.Repo().SearchIdeas(ctx, domain.IdeaSearchFilter{UserID: userID, Query: "captured from web"})
		require.NoError(s.T(), err)
		require.Len(s.T(), found, 1)
		assert.Equal(s.T(), domain.IdeaStatusInbox, found[0].Status)
	})

	s.Run("card keeps line breaks of a body captured via the form", func() {
		w := s.postIdea(r, "multiline first\r\nmultiline second\r\n\r\nmultiline paragraph")
		require.Equal(s.T(), http.StatusSeeOther, w.Code)

		html := s.getIdeasPage(r, "/web/ideas").Body.String()

		assert.Contains(s.T(), html, "<p>multiline first<br>multiline second</p>\n<p>multiline paragraph</p>")
	})

	s.Run("POST with empty body re-renders with an error", func() {
		before, err := s.Repo().ListIdeas(ctx, domain.IdeaFilter{UserID: userID})
		require.NoError(s.T(), err)

		w := s.postIdea(r, "  ")

		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "body is required")
		after, err := s.Repo().ListIdeas(ctx, domain.IdeaFilter{UserID: userID})
		require.NoError(s.T(), err)
		assert.Len(s.T(), after, len(before))
	})
}

func (s *IntegrationTestSuite) TestIdeasSpikeWeb() {
	ctx := s.Context()
	now := time.Now()
	r := s.ideasRouter(ctx)

	older := s.createIdea(ctx, "older spike thought", now.Add(-2*time.Hour))
	s.setIdeaStatus(ctx, older, domain.IdeaStatusSpike)
	newer := s.createIdea(ctx, "newer spike thought", now.Add(-time.Hour))
	s.setIdeaStatus(ctx, newer, domain.IdeaStatusSpike)
	s.createIdea(ctx, "inbox thought", now)
	someday := s.createIdea(ctx, "someday thought", now)
	s.setIdeaStatus(ctx, someday, domain.IdeaStatusSomeday)
	blocked := s.createIdea(ctx, "blocked thought", now)
	s.setIdeaStatus(ctx, blocked, domain.IdeaStatusSpike)
	s.resolveIdea(ctx, blocked, domain.IdeaResolutionBlocked, now)
	otherCtx := s.otherUserContext(ctx)
	foreign := s.createIdea(otherCtx, "other user's spike", now)
	s.setIdeaStatus(otherCtx, foreign, domain.IdeaStatusSpike)

	w := s.getIdeasPage(r, "/web/ideas/spike")

	require.Equal(s.T(), http.StatusOK, w.Code)
	html := w.Body.String()
	assert.Contains(s.T(), html, `href="/web/ideas"`)
	assert.Equal(s.T(), 2, strings.Count(html, "<article"))
	assert.Contains(s.T(), html, "<span></span><span>"+now.Add(-time.Hour).Format("2006-01-02")+"</span></footer>")
	newerIdx := strings.Index(html, "<p>newer spike thought</p>")
	require.Greater(s.T(), newerIdx, -1)
	assert.Greater(s.T(), strings.Index(html, "<p>older spike thought</p>"), newerIdx)
	assert.NotContains(s.T(), html, "inbox thought")
	assert.NotContains(s.T(), html, "someday thought")
	assert.NotContains(s.T(), html, "blocked thought")
	assert.NotContains(s.T(), html, "other user")
}

func (s *IntegrationTestSuite) TestIdeasSearchWeb() {
	ctx := s.Context()
	now := time.Now()
	r := s.ideasRouter(ctx)

	s.Run("empty query shows the 50 newest ideas in any status", func() {
		for i := 0; i <= 50; i++ {
			s.createIdea(ctx, fmt.Sprintf("latest idea %02d", i), now.Add(time.Duration(i+1)*time.Hour))
		}
		blocked := s.createIdea(ctx, "blocked latest idea", now.Add(100*time.Hour))
		s.setIdeaStatus(ctx, blocked, domain.IdeaStatusSpike)
		s.resolveIdea(ctx, blocked, domain.IdeaResolutionBlocked, now)

		w := s.getIdeasPage(r, "/web/ideas/search")

		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()
		assert.Contains(s.T(), html, `<fieldset role="group">`)
		assert.Contains(s.T(), html, `href="/web/ideas"`)
		assert.Equal(s.T(), 50, strings.Count(html, "<article"))
		assert.Contains(s.T(), html, "<p>blocked latest idea</p>\n<footer style=\"display: flex; justify-content: space-between\"><span>resolved · blocked</span>")
		assert.Contains(s.T(), html, "<p>latest idea 50</p>\n<footer style=\"display: flex; justify-content: space-between\"><span>inbox</span>")
		assert.Contains(s.T(), html, "latest idea 02")
		assert.NotContains(s.T(), html, "latest idea 01")
		assert.NotContains(s.T(), html, "latest idea 00")
		assert.Less(s.T(), strings.Index(html, "latest idea 50"), strings.Index(html, "latest idea 49"))
	})

	s.Run("comma-separated phrases match any status, case-insensitive", func() {
		s.createIdea(ctx, "Learn to SAIL a boat", now)
		dropped := s.createIdea(ctx, "yacht trip", now)
		s.resolveIdea(ctx, dropped, domain.IdeaResolutionDropped, now)
		both := s.createIdea(ctx, "sail the yacht around", now.Add(-time.Hour))
		duplicate := s.createIdea(ctx, "cruise somewhere", now)
		_, _, err := ideas.ResolveIdea(ctx, nil, ideas.ResolveIdeaInput{IdeaID: duplicate, Resolution: "merged", MergedIntoID: &both})
		require.NoError(s.T(), err)
		s.createIdea(ctx, "unrelated thought", now)
		s.createIdea(s.otherUserContext(ctx), "other user's sail", now)

		w := s.getIdeasPage(r, "/web/ideas/search?"+url.Values{"q": {" sail , , yacht "}}.Encode())

		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()
		assert.Contains(s.T(), html, `value=" sail , , yacht "`)
		assert.Equal(s.T(), 3, strings.Count(html, "<article"))
		assert.Contains(s.T(), html, "<p>yacht trip</p>\n<footer style=\"display: flex; justify-content: space-between\"><span>resolved · dropped</span>")
		assert.Contains(s.T(), html, "<p>sail the yacht around</p>\n<footer style=\"display: flex; justify-content: space-between\"><span>inbox · ×2</span>")
		assert.NotContains(s.T(), html, "unrelated thought")
		assert.NotContains(s.T(), html, "other user&#39;s sail")
		// matched by both phrases, so ranked first despite being oldest
		assert.Less(s.T(), strings.Index(html, "sail the yacht around"), strings.Index(html, "Learn to SAIL a boat"))
	})

	s.Run("more than 5 phrases shows an error", func() {
		w := s.getIdeasPage(r, "/web/ideas/search?"+url.Values{"q": {"a,b,c,d,e,f"}}.Encode())

		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "maximum 5 comma-separated phrases allowed")
		assert.NotContains(s.T(), w.Body.String(), "<article>")
	})
}

func (s *IntegrationTestSuite) postIdeaForm(r *gin.Engine, target string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func (s *IntegrationTestSuite) TestIdeasEditWeb() {
	ctx := s.Context()
	now := time.Now()
	r := s.ideasRouter(ctx)

	s.Run("open idea cards are links with a pencil, resolved cards aren't", func() {
		inbox := s.createIdea(ctx, "linked inbox idea", now)
		spike := s.createIdea(ctx, "linked spike idea", now)
		s.setIdeaStatus(ctx, spike, domain.IdeaStatusSpike)
		someday := s.createIdea(ctx, "linked someday idea", now)
		s.setIdeaStatus(ctx, someday, domain.IdeaStatusSomeday)
		dropped := s.createIdea(ctx, "linked dropped idea", now)
		s.resolveIdea(ctx, dropped, domain.IdeaResolutionDropped, now)

		// cardStart is everything from the card's link up to its first paragraph.
		cardStart := func(id int64, body string) string {
			return fmt.Sprintf(`<a href="/web/ideas/%d" style="--pico-color: inherit; --pico-text-decoration: none; color: inherit; text-decoration: none"><article style="position: relative">`+"\n"+
				`<span style="position: absolute; top: 0.5rem; right: 0.75rem" aria-label="Edit">✎</span>`+"\n"+
				`<p>%s</p>`, id, body)
		}
		assert.Contains(s.T(), s.getIdeasPage(r, "/web/ideas").Body.String(), cardStart(inbox, "linked inbox idea"))
		assert.Contains(s.T(), s.getIdeasPage(r, "/web/ideas/spike").Body.String(), cardStart(spike, "linked spike idea"))
		search := s.getIdeasPage(r, "/web/ideas/search?q=linked").Body.String()
		assert.Contains(s.T(), search, cardStart(someday, "linked someday idea"))
		assert.NotContains(s.T(), search, fmt.Sprintf(`href="/web/ideas/%d"`, dropped))
		assert.Contains(s.T(), search, "<article style=\"position: relative\">\n<p>linked dropped idea</p>", "resolved card has no link and no pencil")
	})

	s.Run("GET shows the body in the textarea", func() {
		id := s.createIdea(ctx, "edit me please", now)

		w := s.getIdeasPage(r, fmt.Sprintf("/web/ideas/%d", id))

		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()
		assert.Contains(s.T(), html, ">edit me please</textarea>")
		assert.Contains(s.T(), html, fmt.Sprintf(`action="/web/ideas/%d"`, id))
		assert.Contains(s.T(), html, fmt.Sprintf(`action="/web/ideas/%d/drop"`, id))
		assert.Contains(s.T(), html, `href="/web/ideas"`, "back link to the inbox")
	})

	s.Run("POST replaces the body and redirects to the list page of its status", func() {
		for status, page := range map[domain.IdeaStatus]string{
			domain.IdeaStatusInbox:   "/web/ideas",
			domain.IdeaStatusSpike:   "/web/ideas/spike",
			domain.IdeaStatusSomeday: "/web/ideas/search",
		} {
			id := s.createIdea(ctx, "old body "+string(status), now.Add(-time.Hour))
			if status != domain.IdeaStatusInbox {
				s.setIdeaStatus(ctx, id, status)
			}
			before := s.getIdea(ctx, id)

			w := s.postIdeaForm(r, fmt.Sprintf("/web/ideas/%d", id), url.Values{"body": {"new body " + string(status)}})

			assert.Equal(s.T(), http.StatusSeeOther, w.Code)
			assert.Equal(s.T(), page, w.Header().Get("Location"))
			after := s.getIdea(ctx, id)
			assert.Equal(s.T(), "new body "+string(status), after.Body, "body is replaced, not appended")
			assert.Equal(s.T(), status, after.Status)
			assert.True(s.T(), after.UpdatedAt.After(before.UpdatedAt))
		}
	})

	s.Run("empty body re-renders with an error and keeps the body", func() {
		id := s.createIdea(ctx, "keep this body", now)

		w := s.postIdeaForm(r, fmt.Sprintf("/web/ideas/%d", id), url.Values{"body": {"  "}})

		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "body is required")
		assert.Equal(s.T(), "keep this body", s.getIdea(ctx, id).Body)
	})

	s.Run("resolved idea shows no forms and can't be saved", func() {
		id := s.createIdea(ctx, "resolved body", now)
		s.resolveIdea(ctx, id, domain.IdeaResolutionDropped, now)

		w := s.getIdeasPage(r, fmt.Sprintf("/web/ideas/%d", id))
		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()
		assert.Contains(s.T(), html, "resolved body")
		assert.Contains(s.T(), html, "resolved · dropped")
		assert.NotContains(s.T(), html, "<textarea")
		assert.NotContains(s.T(), html, "/drop")

		w = s.postIdeaForm(r, fmt.Sprintf("/web/ideas/%d", id), url.Values{"body": {"changed"}})
		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "idea is resolved")
		assert.Equal(s.T(), "resolved body", s.getIdea(ctx, id).Body)
	})

	s.Run("unknown or another user's idea is 404", func() {
		foreign := s.createIdea(s.otherUserContext(ctx), "foreign idea", now)
		for _, target := range []string{fmt.Sprintf("/web/ideas/%d", foreign), "/web/ideas/999999999"} {
			assert.Equal(s.T(), http.StatusNotFound, s.getIdeasPage(r, target).Code, target)
			assert.Equal(s.T(), http.StatusNotFound, s.postIdeaForm(r, target, url.Values{"body": {"x"}}).Code, target)
		}
		other, err := s.Repo().GetIdea(ctx, foreign, gateways.UserIDFromContext(ctx)+1)
		require.NoError(s.T(), err)
		assert.Equal(s.T(), "foreign idea", other.Body)
	})
}

func (s *IntegrationTestSuite) TestIdeasDropWeb() {
	ctx := s.Context()
	now := time.Now()
	r := s.ideasRouter(ctx)

	s.Run("drop resolves as dropped and redirects to the previous list page", func() {
		inbox := s.createIdea(ctx, "drop me inbox", now)
		spike := s.createIdea(ctx, "drop me spike", now)
		s.setIdeaStatus(ctx, spike, domain.IdeaStatusSpike)

		w := s.postIdeaForm(r, fmt.Sprintf("/web/ideas/%d/drop", inbox), url.Values{})
		assert.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), "/web/ideas", w.Header().Get("Location"))
		dropped := s.getIdea(ctx, inbox)
		assert.Equal(s.T(), domain.IdeaStatusResolved, dropped.Status)
		require.NotNil(s.T(), dropped.Resolution)
		assert.Equal(s.T(), domain.IdeaResolutionDropped, *dropped.Resolution)
		assert.NotNil(s.T(), dropped.ResolvedAt)
		assert.NotContains(s.T(), s.getIdeasPage(r, "/web/ideas").Body.String(), "drop me inbox")

		w = s.postIdeaForm(r, fmt.Sprintf("/web/ideas/%d/drop", spike), url.Values{})
		assert.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), "/web/ideas/spike", w.Header().Get("Location"))
	})

	s.Run("dropping a resolved idea re-renders with an error", func() {
		id := s.createIdea(ctx, "already expired", now)
		s.resolveIdea(ctx, id, domain.IdeaResolutionExpired, now)

		w := s.postIdeaForm(r, fmt.Sprintf("/web/ideas/%d/drop", id), url.Values{})

		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "idea is resolved")
		assert.Equal(s.T(), domain.IdeaResolutionExpired, *s.getIdea(ctx, id).Resolution)
	})

	s.Run("unknown or another user's idea is 404", func() {
		foreign := s.createIdea(s.otherUserContext(ctx), "foreign drop", now)
		for _, target := range []string{fmt.Sprintf("/web/ideas/%d/drop", foreign), "/web/ideas/999999999/drop"} {
			assert.Equal(s.T(), http.StatusNotFound, s.postIdeaForm(r, target, url.Values{}).Code, target)
		}
		other, err := s.Repo().GetIdea(ctx, foreign, gateways.UserIDFromContext(ctx)+1)
		require.NoError(s.T(), err)
		assert.Equal(s.T(), domain.IdeaStatusInbox, other.Status)
	})
}

func (s *IntegrationTestSuite) TestIdeasWeb_ReturnTo() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	r := s.ideasRouter(ctx)

	cases := []struct {
		name     string
		returnTo string
		location string
	}{
		{"a /web/ path", "/web/plan", "/web/plan"},
		{"another host", "https://example.com", "/web/ideas"},
		{"a protocol-relative URL", "//example.com", "/web/ideas"},
		{"a path outside /web/", "/app/mcp", "/web/ideas"},
	}
	for _, tc := range cases {
		s.Run(tc.name, func() {
			body := "idea for " + tc.name
			w := s.postIdeaForm(r, "/web/ideas", url.Values{"body": {body}, "return_to": {tc.returnTo}})

			assert.Equal(s.T(), http.StatusSeeOther, w.Code)
			assert.Equal(s.T(), tc.location, w.Header().Get("Location"))
			found, err := s.Repo().SearchIdeas(ctx, domain.IdeaSearchFilter{UserID: userID, Query: body})
			require.NoError(s.T(), err)
			assert.Len(s.T(), found, 1)
		})
	}
}
