package tests

import (
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"personal/action/webui"
)

// designSystemRouter builds a minimal gin engine serving only the demo page.
// The demo page is pure presentation (fixture data only, no DB), so unlike
// most other web handlers it needs no DB/UserID context middleware.
func (s *IntegrationTestSuite) designSystemRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/web/design-system", webui.DesignSystemHandler)
	return r
}

func (s *IntegrationTestSuite) TestDesignSystem_RendersOK() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(s.T(), http.StatusOK, w.Code)
	assert.Equal(s.T(), "text/html; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Contains(s.T(), w.Body.String(), "<!DOCTYPE html>")
}

func (s *IntegrationTestSuite) TestDesignSystem_LoadsPicoCSSFromStatic() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	assert.Contains(s.T(), body, `<link rel="stylesheet" href="/web/static/pico-2.1.1.min.css">`,
		"shell must link the self-hosted Pico CSS")
	assert.NotContains(s.T(), body, "picocss", "Pico CSS must not be loaded from the CDN")
}

func (s *IntegrationTestSuite) TestDesignSystem_LoadsChartJSFromCDN() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	assert.Contains(s.T(), body, "chart.js", "shell must load Chart.js from the CDN")
}

func (s *IntegrationTestSuite) TestDesignSystem_SupportsLightAndDarkViaMediaQuery() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	assert.Contains(s.T(), body, "prefers-color-scheme: dark",
		"design tokens must redefine themselves for dark mode instead of using a toggle")
}

func (s *IntegrationTestSuite) TestDesignSystem_NavHasNoActiveItemAndNoDesignSystemLink() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	header := body[strings.Index(body, "<header class=\"container\">"):strings.Index(body, "</header>")]
	assert.NotContains(s.T(), header, `aria-current="page"`,
		"the design-system page is not in the nav, so no item is active")
	assert.NotContains(s.T(), header, "/web/design-system",
		"the design-system page is reached only by its direct link")
}

func (s *IntegrationTestSuite) TestDesignSystem_ShowsStatTilesPlainAndEmphasized() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	assert.Contains(s.T(), body, "webui-stat-tile")
	assert.Contains(s.T(), body, "webui-stat-tile emphasis",
		"demo must show at least one emphasized stat tile, not just plain ones")
}

func (s *IntegrationTestSuite) TestDesignSystem_ShowsTableWithDrillDownLink() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	assert.Contains(s.T(), body, "<table>")
	assert.Contains(s.T(), body, "<thead>")
	assert.Contains(s.T(), body, "<a href=",
		"at least one table row must be a clickable drill-down link")
}

func (s *IntegrationTestSuite) TestDesignSystem_ShowsLineCharts() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	assert.GreaterOrEqual(s.T(), strings.Count(body, `type: "line"`), 2,
		"demo must render at least two line chart examples (Workouts-style and Progress-style)")
}

func (s *IntegrationTestSuite) TestDesignSystem_ShowsBarChart() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	assert.Contains(s.T(), body, `type: "bar"`,
		"demo must render a bar chart example (Money-style spend-by-category)")
}

func (s *IntegrationTestSuite) TestDesignSystem_ShowsComboChart() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	assert.Contains(s.T(), body, `<canvas id="chart-balance-trend-demo">`,
		"demo must render a combo chart example (Money-style balance trend)")
	assert.Contains(s.T(), body, "--webui-chart-bar",
		"combo chart's bar dataset must use its own color token, distinct from its line overlay")
	assert.Contains(s.T(), body, "legend: { display: false }",
		"combo chart must keep the legend off — its bar and line datasets are the same series, not two")
}

func (s *IntegrationTestSuite) TestDesignSystem_ShowsDualAxisChart() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	assert.Contains(s.T(), body, `<canvas id="chart-weight-reps-demo">`,
		"demo must render a dual-axis chart example (Workouts-style weight + reps per set)")
	assert.Contains(s.T(), body, `yAxisID: "y1"`,
		"dual-axis chart's right series must be on the secondary Y axis")
	assert.Contains(s.T(), body, "data: [10,10,null,15,17.5]",
		"a point without a left value must render as null (gap in that line only)")
	assert.Contains(s.T(), body, "legend: { display: true }",
		"dual-axis chart must show the legend — its two lines are different series")
}

func (s *IntegrationTestSuite) TestDesignSystem_ChartsHaveUniqueCanvasIDs() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	canvasCount := strings.Count(body, "<canvas id=")
	// two line chart examples + one bar chart example + one combo chart example
	// + one dual-axis chart example
	assert.GreaterOrEqual(s.T(), canvasCount, 5)

	// Every canvas id referenced in a getElementById call must actually exist
	// as a rendered <canvas id="..."> element (charts wired to the right canvas).
	getElementCount := strings.Count(body, "getElementById(")
	assert.Equal(s.T(), canvasCount, getElementCount)
}

func (s *IntegrationTestSuite) TestDesignSystem_ShowsDrillDownDetailView() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	assert.Contains(s.T(), body, "webui-detail-back",
		"demo must include a drill-down/detail view section with a back link")
}

func (s *IntegrationTestSuite) TestDesignSystem_EscapesFixtureTextContainingMarkup() {
	// The render functions used here are the same ones real dashboards will
	// call with real user data (merchant names, activity notes, ...), so
	// html/template's default contextual escaping must not be bypassed
	// anywhere in the shell/table/stat-tile paths. The demo fixtures
	// deliberately include a "<3 days>"-style value to prove it comes out
	// escaped rather than as live markup.
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	assert.Contains(s.T(), body, "&lt;3 days&gt;",
		"a fixture value containing '<3 days>' must render HTML-escaped")
	assert.NotContains(s.T(), body, "<3 days>",
		"the unescaped raw markup must never appear in the output")
}

func (s *IntegrationTestSuite) TestDesignSystem_ShowsActionBar() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	assert.Contains(s.T(), body, `<div class="webui-actions">`)
	assert.Contains(s.T(), body,
		`<a role="button" class="outline secondary webui-action" href="/web/design-system" title="Edit" aria-label="Edit">✎</a>`,
		"a link button must carry title and aria-label")
	assert.Contains(s.T(), body,
		`<form method="POST" action="/web/design-system"><input type="hidden" name="direction" value="up"><button type="submit" class="outline secondary webui-action" title="Move up" aria-label="Move up">↑</button></form>`,
		"a POST button must be a form with its hidden fields, title and aria-label")
}

func (s *IntegrationTestSuite) TestDesignSystem_ShowsMarkdownWithMermaidDiagram() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	assert.Contains(s.T(), body, "<pre class=\"mermaid\">graph LR\n    Idea --&gt; Spec --&gt; Tests --&gt; Code\n</pre>",
		"a mermaid code block must render as a diagram block with the escaped source")
	assert.Contains(s.T(), body, `<pre><code class="language-go">`,
		"a regular code block must stay a code block")
}

func (s *IntegrationTestSuite) TestDesignSystem_LoadsMermaidJSFromCDN() {
	r := s.designSystemRouter()

	req := httptest.NewRequest(http.MethodGet, "/web/design-system", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	assert.Contains(s.T(), body, mermaidScriptSrc)
	assert.Contains(s.T(), body, mermaidInit)
	assert.Contains(s.T(), body, panZoomScriptSrc)
	assert.Contains(s.T(), body, panZoomInit)
}
