package tests

// Covers the installable web app from docs/functions/webui-spec.md: manifest,
// service worker, offline page, self-hosted static files and the shell's
// links to them. All routes are public, so the router has no auth.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"personal/action/webui"
	"personal/transport/web"
)

func (s *IntegrationTestSuite) pwaRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	web.Register(r, s.Repo(), nil, false)
	return r
}

func pwaGet(r *gin.Engine, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func (s *IntegrationTestSuite) TestPWAManifest_ServedWithoutSession() {
	w := pwaGet(s.pwaRouter(), "/manifest.webmanifest")
	assert.Equal(s.T(), http.StatusOK, w.Code)
	assert.Equal(s.T(), "application/manifest+json", w.Header().Get("Content-Type"))
}

func (s *IntegrationTestSuite) TestPWAManifest_ValidWithIconsThatExist() {
	r := s.pwaRouter()
	w := pwaGet(r, "/manifest.webmanifest")

	var m struct {
		Name      string `json:"name"`
		ShortName string `json:"short_name"`
		StartURL  string `json:"start_url"`
		Scope     string `json:"scope"`
		Display   string `json:"display"`
		Icons     []struct {
			Src     string `json:"src"`
			Sizes   string `json:"sizes"`
			Purpose string `json:"purpose"`
		} `json:"icons"`
	}
	require.NoError(s.T(), json.Unmarshal(w.Body.Bytes(), &m))
	assert.Equal(s.T(), "Personal", m.Name)
	assert.Equal(s.T(), "Personal", m.ShortName)
	assert.Equal(s.T(), "/web/plan", m.StartURL)
	assert.Equal(s.T(), "/", m.Scope)
	assert.Equal(s.T(), "standalone", m.Display)
	require.Len(s.T(), m.Icons, 3)
	hasMaskable := false
	for _, icon := range m.Icons {
		assert.Equal(s.T(), http.StatusOK, pwaGet(r, icon.Src).Code, icon.Src)
		hasMaskable = hasMaskable || icon.Purpose == "maskable"
	}
	assert.True(s.T(), hasMaskable, "one icon must be maskable")
}

func (s *IntegrationTestSuite) TestServiceWorker_ServedFromRootWithoutSession() {
	w := pwaGet(s.pwaRouter(), "/sw.js")
	assert.Equal(s.T(), http.StatusOK, w.Code)
	assert.Equal(s.T(), "text/javascript; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Equal(s.T(), "no-cache", w.Header().Get("Cache-Control"))
}

func (s *IntegrationTestSuite) TestServiceWorker_ListsCachedFiles() {
	body := pwaGet(s.pwaRouter(), "/sw.js").Body.String()
	for _, u := range []string{
		`"/web/offline"`,
		`"/web/static/pico-2.1.1.min.css"`,
		`"/web/static/icons/icon-192.png"`,
		`"/web/static/icons/icon-512.png"`,
		`"/web/static/icons/icon-maskable-512.png"`,
		`"/web/static/icons/apple-touch-icon.png"`,
	} {
		assert.Contains(s.T(), body, u)
	}
	assert.Contains(s.T(), body, `request.method !== "GET"`, "POST and other methods are not intercepted")
	assert.Contains(s.T(), body, `request.mode === "navigate"`)
}

func (s *IntegrationTestSuite) TestServiceWorker_CacheNameIsStableContentHash() {
	r := s.pwaRouter()
	cacheName := regexp.MustCompile(`const CACHE = "(personal-[0-9a-f]{16})";`)
	first := cacheName.FindStringSubmatch(pwaGet(r, "/sw.js").Body.String())
	second := cacheName.FindStringSubmatch(pwaGet(r, "/sw.js").Body.String())
	require.Len(s.T(), first, 2, "cache name must be a content hash")
	require.Len(s.T(), second, 2)
	assert.Equal(s.T(), first[1], second[1])
	// A change of a cached file changes the name: the name is the hash of the
	// cached files, and every one of them is served from the embedded copy.
	for _, u := range []string{"/web/offline", "/web/static/pico-2.1.1.min.css"} {
		assert.Equal(s.T(), http.StatusOK, pwaGet(r, u).Code, u)
	}
}

func (s *IntegrationTestSuite) TestOfflinePage_ServedWithoutSession() {
	w := pwaGet(s.pwaRouter(), "/web/offline")
	assert.Equal(s.T(), http.StatusOK, w.Code)
	assert.Equal(s.T(), "text/html; charset=utf-8", w.Header().Get("Content-Type"))

	body := w.Body.String()
	assert.Contains(s.T(), body, `<link rel="stylesheet" href="/web/static/pico-2.1.1.min.css">`)
	assert.NotContains(s.T(), body, "cdn.jsdelivr.net", "offline page must not load anything from the CDN")
	assert.NotContains(s.T(), body, "<script", "offline page has no JS")
	assert.Contains(s.T(), body, `<a role="button" href="">Try again</a>`)
	assert.NotContains(s.T(), body, "<nav", "offline page has no nav")
	assert.NotContains(s.T(), body, "/web/logout")
}

func (s *IntegrationTestSuite) TestStatic_PicoCSSWithLongCache() {
	w := pwaGet(s.pwaRouter(), "/web/static/pico-2.1.1.min.css")
	assert.Equal(s.T(), http.StatusOK, w.Code)
	assert.Contains(s.T(), w.Header().Get("Content-Type"), "text/css")
	assert.Equal(s.T(), "public, max-age=31536000, immutable", w.Header().Get("Cache-Control"))
	assert.Contains(s.T(), w.Body.String(), "Pico CSS")
}

func (s *IntegrationTestSuite) TestStatic_IconWithDayCache() {
	w := pwaGet(s.pwaRouter(), "/web/static/icons/icon-192.png")
	assert.Equal(s.T(), http.StatusOK, w.Code)
	assert.Equal(s.T(), "image/png", w.Header().Get("Content-Type"))
	assert.Equal(s.T(), "public, max-age=86400", w.Header().Get("Cache-Control"))
}

func (s *IntegrationTestSuite) TestStatic_UnknownPathOrDirectoryIs404() {
	r := s.pwaRouter()
	for _, path := range []string{"/web/static/nope.css", "/web/static/icons/", "/web/static/", "/web/static/../pwa.go"} {
		assert.Equal(s.T(), http.StatusNotFound, pwaGet(r, path).Code, path)
	}
}

func TestRenderPage_PWALinksInShell(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, webui.RenderPage(&buf, webui.PageData{Title: "Test Page", Content: "<p>x</p>"}))
	body := buf.String()

	assert.Contains(t, body, `<link rel="manifest" href="/manifest.webmanifest">`)
	assert.Contains(t, body, `<link rel="stylesheet" href="/web/static/pico-2.1.1.min.css">`)
	assert.Contains(t, body, `<link rel="apple-touch-icon" href="/web/static/icons/apple-touch-icon.png">`)
	assert.Contains(t, body, `<meta name="theme-color" media="(prefers-color-scheme: light)" content="#ffffff">`)
	assert.Contains(t, body, `<meta name="theme-color" media="(prefers-color-scheme: dark)" content="#13171f">`)
	assert.Contains(t, body, `navigator.serviceWorker.register("/sw.js")`)
	assert.NotContains(t, body, "picocss", "Pico CSS must not be loaded from the CDN")
}
