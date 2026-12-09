package core

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
)

func TestNormalizeBasePath(t *testing.T) {
	assert.Equal(t, "", NormalizeBasePath(""))
	assert.Equal(t, "", NormalizeBasePath("/"))
	assert.Equal(t, "/seanime", NormalizeBasePath("seanime"))
	assert.Equal(t, "/seanime", NormalizeBasePath("/seanime/"))
	assert.Equal(t, "/b", NormalizeBasePath("/a/../b/"))
	assert.Equal(t, "", NormalizeBasePath("/bad?path"))
	assert.Equal(t, "", NormalizeBasePath(`/bad"path`))
	assert.Equal(t, "", NormalizeBasePath("/bad path"))
}

func TestStripBasePathMiddleware(t *testing.T) {
	e := echo.New()
	e.Pre(stripBasePathMiddleware("/seanime"))
	e.GET("/api/v1/ping", func(c echo.Context) error { return c.String(http.StatusOK, c.Request().URL.Path) })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/seanime/api/v1/ping", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/api/v1/ping", rec.Body.String())

	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/api/v1/ping", rec.Body.String())
}

func TestPrefixManifestPaths(t *testing.T) {
	manifest := []byte(`{"start_url":"/","icons":[{"src":"/icons/a.png"}]}`)
	out := string(prefixManifestPaths(manifest, "/seanime"))
	assert.Contains(t, out, `"start_url":"/seanime/"`)
	assert.Contains(t, out, `"src":"/seanime/icons/a.png"`)
}

func TestInjectBasePathIntoIndex(t *testing.T) {
	index := []byte(`<head><script src="/static/js/index.js"></script><link href="/manifest.json"></head>`)
	out := string(injectBasePathIntoIndex(index, "/seanime"))
	assert.Contains(t, out, `window.__SEANIME_BASE_PATH__="/seanime"`)
	assert.Contains(t, out, `src="/seanime/static/js/index.js"`)
	assert.Contains(t, out, `href="/seanime/manifest.json"`)
	assert.Contains(t, out, `<base href="/seanime/">`)
	root := string(injectBasePathIntoIndex(index, ""))
	assert.Contains(t, root, `<base href="/">`)
	assert.NotContains(t, root, `__SEANIME_BASE_PATH__`)
}
