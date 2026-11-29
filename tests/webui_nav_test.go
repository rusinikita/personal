package tests

// Covers the header navigation from docs/functions/webui-spec.md: a row of
// section links on wide screens, one "Menu" dropdown on narrow ones, no
// Design System link, and the root redirect to the plan screen.

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"personal/action/webui"
	"personal/transport/web"
)

var navSectionLinks = []string{
	`<a href="/web/plan"`,
	`<a href="/web/workouts"`,
	`<a href="/web/progress/browse"`,
	`<a href="/web/achievements"`,
	`<a href="/web/money"`,
	`<a href="/web/ideas"`,
	`<a href="/web/docs"`,
	`<a href="/web/learning"`,
}

func renderNavPage(t *testing.T, userName string) string {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, webui.RenderPage(&buf, webui.PageData{
		Title:    "Test Page",
		Nav:      webui.BuildNav(webui.NavWorkouts),
		UserName: userName,
		Content:  "<p>content</p>",
	}))
	return buf.String()
}

// navBlock returns the part of body from the <ul> with the given class to the
// next layout's <ul> (or the end of the nav).
func navBlock(t *testing.T, body, class string) string {
	t.Helper()
	start := strings.Index(body, `<ul class="`+class+`">`)
	require.NotEqual(t, -1, start, "nav block %s must be rendered", class)
	rest := body[start:]
	end := strings.Index(rest, "</nav>")
	if next := strings.Index(rest[1:], `<ul class="webui-nav-`); next != -1 && next+1 < end {
		end = next + 1
	}
	return rest[:end]
}

func assertInOrder(t *testing.T, block string, items []string) {
	t.Helper()
	last := -1
	for _, item := range items {
		idx := strings.Index(block, item)
		require.NotEqual(t, -1, idx, "missing %s", item)
		assert.Greater(t, idx, last, "%s is out of order", item)
		last = idx
	}
}

func TestRenderPage_NavWideRowListsSectionsInOrderAndUserMenu(t *testing.T) {
	wide := navBlock(t, renderNavPage(t, "alice"), "webui-nav-wide")
	assertInOrder(t, wide, append(append([]string{}, navSectionLinks...),
		`<summary>alice</summary>`, `href="/web/profile"`, `href="/web/logout"`))
	assert.NotContains(t, wide, "/web/design-system")
}

func TestRenderPage_NavNarrowMenuListsSectionsDividerAndUserLinks(t *testing.T) {
	narrow := navBlock(t, renderNavPage(t, "alice"), "webui-nav-narrow")
	assert.Contains(t, narrow, `<details class="dropdown">`)
	assertInOrder(t, narrow, append(append([]string{`<summary>Menu</summary>`}, navSectionLinks...),
		`<hr>`, `href="/web/profile"`, `href="/web/logout"`))
	assert.NotContains(t, narrow, "/web/design-system")
}

func TestRenderPage_NavActiveSectionMarkedInBothLayouts(t *testing.T) {
	body := renderNavPage(t, "alice")
	active := `<a href="/web/workouts" aria-current="page">`
	assert.Contains(t, navBlock(t, body, "webui-nav-wide"), active)
	assert.Contains(t, navBlock(t, body, "webui-nav-narrow"), active)
	assert.Equal(t, 2, strings.Count(body, `aria-current="page">`), "only the active section is marked")
}

func TestRenderPage_NavWithoutUserNameHasNoUserLinks(t *testing.T) {
	body := renderNavPage(t, "")
	assert.NotContains(t, body, `href="/web/profile"`)
	assert.NotContains(t, body, `href="/web/logout"`)
	narrow := navBlock(t, body, "webui-nav-narrow")
	assert.NotContains(t, narrow, `<hr>`)
	assertInOrder(t, narrow, navSectionLinks)
}

func TestRenderPage_NavMediaQuerySwitchesLayouts(t *testing.T) {
	body := renderNavPage(t, "alice")
	assert.Contains(t, body, `@media (max-width: 1023.98px)`)
	assert.Contains(t, body, `.webui-nav-wide { display: none; }`)
	assert.Contains(t, body, `.webui-nav-narrow { display: flex; }`)
}

func TestBuildNav(t *testing.T) {
	nav := webui.BuildNav(webui.NavProgress)
	labels := make([]string, 0, len(nav))
	for _, item := range nav {
		labels = append(labels, item.Label)
		assert.Equal(t, item.Label == "Progress", item.Active, "%s active flag", item.Label)
	}
	assert.Equal(t, []string{"Plan", "Workouts", "Progress", "Achievements", "Money", "Ideas", "Docs", "Learning"}, labels)
}

func (s *IntegrationTestSuite) TestRootRedirect() {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	web.Register(r, s.Repo(), nil, true)

	for _, path := range []string{"/", "/web", "/web/"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(s.T(), http.StatusFound, w.Code, path)
		assert.Equal(s.T(), "/web/plan", w.Header().Get("Location"), path)
	}
}
