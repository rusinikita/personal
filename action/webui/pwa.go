package webui

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"text/template"

	"github.com/gin-gonic/gin"
)

// Installable web app (PWA): the manifest, the service worker, the offline
// page and the self-hosted static files. All of them are public and hold no
// user data (see docs/functions/webui-spec.md).

const (
	staticURLPrefix = "/web/static/"
	offlineURL      = "/web/offline"

	// PicoCSSURL is the self-hosted, version-pinned Pico CSS the shell and the
	// offline page link.
	PicoCSSURL = staticURLPrefix + "pico-2.1.1.min.css"

	appName      = "Personal"
	appStartURL  = "/web/plan"
	themeLight   = "#ffffff"
	themeDark    = "#13171f"
	iconsURLPath = staticURLPrefix + "icons/"
)

//go:embed static
var staticFS embed.FS

//go:embed pwa/sw.js
var serviceWorkerSrc string

var serviceWorkerTmpl = template.Must(template.New("sw").Parse(serviceWorkerSrc))

// precacheURLs are the files the service worker caches on install.
var precacheURLs = []string{
	offlineURL,
	PicoCSSURL,
	iconsURLPath + "icon-192.png",
	iconsURLPath + "icon-512.png",
	iconsURLPath + "icon-maskable-512.png",
	iconsURLPath + "apple-touch-icon.png",
}

type manifestIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose,omitempty"`
}

type webManifest struct {
	Name            string         `json:"name"`
	ShortName       string         `json:"short_name"`
	StartURL        string         `json:"start_url"`
	Scope           string         `json:"scope"`
	Display         string         `json:"display"`
	ThemeColor      string         `json:"theme_color"`
	BackgroundColor string         `json:"background_color"`
	Icons           []manifestIcon `json:"icons"`
}

var manifest = webManifest{
	Name:            appName,
	ShortName:       appName,
	StartURL:        appStartURL,
	Scope:           "/",
	Display:         "standalone",
	ThemeColor:      themeLight,
	BackgroundColor: themeLight,
	Icons: []manifestIcon{
		{Src: iconsURLPath + "icon-192.png", Sizes: "192x192", Type: "image/png"},
		{Src: iconsURLPath + "icon-512.png", Sizes: "512x512", Type: "image/png"},
		{Src: iconsURLPath + "icon-maskable-512.png", Sizes: "512x512", Type: "image/png", Purpose: "maskable"},
	},
}

var (
	pwaOnce          sync.Once
	offlinePageBytes []byte
	serviceWorker    []byte
	pwaErr           error
)

// buildPWA renders the offline page and the service worker once. The cache
// name in the service worker is a hash of every cached file, so changing any
// of them changes the script and makes browsers install the new worker.
func buildPWA() {
	var offline bytes.Buffer
	if err := tmpl.ExecuteTemplate(&offline, "pages/offline", struct{ PicoURL string }{PicoCSSURL}); err != nil {
		pwaErr = err
		return
	}
	offlinePageBytes = offline.Bytes()

	hash := sha256.New()
	hash.Write(offlinePageBytes)
	for _, u := range precacheURLs[1:] {
		data, err := readStatic(strings.TrimPrefix(u, staticURLPrefix))
		if err != nil {
			pwaErr = err
			return
		}
		hash.Write(data)
	}

	quote := func(v any) string {
		b, _ := json.Marshal(v)
		return string(b)
	}
	var sw bytes.Buffer
	pwaErr = serviceWorkerTmpl.Execute(&sw, map[string]string{
		"CacheName":  quote("personal-" + hex.EncodeToString(hash.Sum(nil))[:16]),
		"Precache":   quote(precacheURLs),
		"OfflineURL": quote(offlineURL),
	})
	serviceWorker = sw.Bytes()
}

func readStatic(name string) ([]byte, error) {
	return fs.ReadFile(staticFS, path.Join("static", name))
}

// ManifestHandler serves GET /manifest.webmanifest.
func ManifestHandler(c *gin.Context) {
	data, err := json.Marshal(manifest)
	if err != nil {
		c.String(http.StatusInternalServerError, "manifest error: %v", err)
		return
	}
	c.Data(http.StatusOK, "application/manifest+json", data)
}

// ServiceWorkerHandler serves GET /sw.js from the root path, so the worker
// controls every page.
func ServiceWorkerHandler(c *gin.Context) {
	pwaOnce.Do(buildPWA)
	if pwaErr != nil {
		c.String(http.StatusInternalServerError, "service worker error: %v", pwaErr)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/javascript; charset=utf-8", serviceWorker)
}

// OfflinePageHandler serves GET /web/offline, the page the service worker
// shows when there is no network.
func OfflinePageHandler(c *gin.Context) {
	pwaOnce.Do(buildPWA)
	if pwaErr != nil {
		c.String(http.StatusInternalServerError, "render error: %v", pwaErr)
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", offlinePageBytes)
}

// StaticHandler serves GET /web/static/*filepath from the embedded static
// files. Directories and unknown paths are 404.
func StaticHandler(c *gin.Context) {
	name := strings.TrimPrefix(path.Clean("/"+c.Param("filepath")), "/")
	if name == "" || name == "." {
		c.Status(http.StatusNotFound)
		return
	}
	data, err := readStatic(name)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	contentType := mime.TypeByExtension(path.Ext(name))
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}
	if staticURLPrefix+name == PicoCSSURL {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		c.Header("Cache-Control", "public, max-age=86400")
	}
	c.Data(http.StatusOK, contentType, data)
}
