package core

import (
	"bytes"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/goccy/go-json"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

func NewEchoApp(app *App, webFS *embed.FS) *echo.Echo {
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.Debug = false
	e.JSONSerializer = &CustomJSONSerializer{}
	e.StdLogger = log.Default()

	distFS, err := fs.Sub(webFS, "web")
	if err != nil {
		app.Logger.Warn().Msg("app: Web UI directory 'web' not found in embedded FS, running in API-only mode")
	}

	basePath := NormalizeBasePath(app.Config.Server.BasePath)
	if basePath != "" {
		app.Logger.Info().Msgf("app: Serving web interface under base path %s", basePath)
		e.Pre(stripBasePathMiddleware(basePath))
	}

	// Always add security headers (X-Frame-Options etc.); HSTS is only emitted on HTTPS by Echo.
	e.Use(middleware.Secure())

	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if strings.HasPrefix(c.Request().URL.Path, "/manga-downloads/") {
				// Downloaded chapters are same-origin app content; never allow cross-site reads.
				if strings.EqualFold(strings.TrimSpace(c.Request().Header.Get("Sec-Fetch-Site")), "cross-site") {
					return echo.ErrForbidden
				}
			}

			return next(c)
		}
	})

	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			cUrl := c.Request().URL.RequestURI()

			if strings.HasPrefix(cUrl, "/api") ||
				strings.HasPrefix(cUrl, "/events") ||
				strings.HasPrefix(cUrl, "/assets") ||
				strings.HasPrefix(cUrl, "/manga-downloads") ||
				strings.HasPrefix(cUrl, "/offline-assets") {
				return next(c)
			}

			c.Response().Header().Set("Cross-Origin-Opener-Policy", "same-origin")
			c.Response().Header().Set("Cross-Origin-Embedder-Policy", "credentialless")

			return next(c)
		}
	})

	if err == nil {
		indexHTML, _ := fs.ReadFile(distFS, "index.html")
		indexHTML = injectBasePathIntoIndex(indexHTML, basePath)
		manifestJSON, _ := fs.ReadFile(distFS, "manifest.json")
		manifestJSON = prefixManifestPaths(manifestJSON, basePath)

		e.Use(middleware.StaticWithConfig(middleware.StaticConfig{
			Filesystem: http.FS(distFS),
			Index:      "__seanime_spa_index__",
			Skipper: func(c echo.Context) bool {
				cUrl := c.Request().URL
				return isReservedWebPath(cUrl.RequestURI())
			},
		}))
		e.GET("/manifest.json", func(c echo.Context) error {
			if len(manifestJSON) == 0 {
				return echo.ErrNotFound
			}
			return c.Blob(http.StatusOK, "application/manifest+json", manifestJSON)
		})
		serveIndex := func(c echo.Context) error {
			if isReservedWebPath(c.Request().URL.RequestURI()) {
				return echo.ErrNotFound
			}
			return c.HTMLBlob(http.StatusOK, indexHTML)
		}
		e.GET("/", serveIndex)
		e.GET("/*", serveIndex)
		app.Logger.Info().Msgf("app: Serving embedded web interface")
	}

	// Serve web assets
	app.Logger.Info().Msgf("app: Web assets path: %s", app.Config.Web.AssetDir)
	e.Static("/assets", app.Config.Web.AssetDir)

	// Serve offline assets
	app.Logger.Info().Msgf("app: Offline assets path: %s", app.Config.Offline.AssetDir)
	e.Static("/offline-assets", app.Config.Offline.AssetDir)

	return e
}

func stripBasePathMiddleware(basePath string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			p := c.Request().URL.Path
			switch {
			case p == basePath:
				p = "/"
			case strings.HasPrefix(p, basePath+"/"):
				p = strings.TrimPrefix(p, basePath)
			}
			c.Request().URL.Path = p
			c.Request().URL.RawPath = ""
			return next(c)
		}
	}
}

// OpenMangaDownloadFile opens a downloaded manga page confined to the download directory.
func OpenMangaDownloadFile(downloadDir, p string) (*os.File, error) {
	name, err := url.PathUnescape(p)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(downloadDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := root.Open(filepath.FromSlash(strings.TrimPrefix(name, "/")))
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		file.Close()
		return nil, echo.ErrNotFound
	}
	return file, nil
}

func isReservedWebPath(uri string) bool {
	for _, prefix := range []string{"/api", "/events", "/assets", "/manga-downloads", "/offline-assets", "/manifest.json"} {
		if strings.HasPrefix(uri, prefix) {
			return true
		}
	}
	return false
}

func injectBasePathIntoIndex(indexHTML []byte, basePath string) []byte {
	if len(indexHTML) == 0 {
		return indexHTML
	}
	out := prefixRootPaths(indexHTML, basePath)
	injection := []byte(`<base href="` + basePath + `/">`)
	if basePath != "" {
		injection = append(injection, []byte(`<script>window.__SEANIME_BASE_PATH__=`+strconv.Quote(basePath)+`</script>`)...)
	}
	return bytes.Replace(out, []byte("<head>"), append([]byte("<head>"), injection...), 1)
}

func prefixManifestPaths(manifestJSON []byte, basePath string) []byte {
	if len(manifestJSON) == 0 || basePath == "" {
		return manifestJSON
	}
	out := strings.ReplaceAll(string(manifestJSON), `": "/`, `": "`+basePath+`/`)
	out = strings.ReplaceAll(out, `":"/`, `":"`+basePath+`/`)
	return []byte(out)
}

func prefixRootPaths(contents []byte, basePath string) []byte {
	if len(contents) == 0 || basePath == "" {
		return contents
	}
	out := string(contents)
	for _, attr := range []string{`href="/`, `src="/`, `content="/`} {
		out = strings.ReplaceAll(out, attr, strings.Replace(attr, `="/`, `="`+basePath+`/`, 1))
	}
	return []byte(out)
}

type CustomJSONSerializer struct{}

func (j *CustomJSONSerializer) Serialize(c echo.Context, i interface{}, indent string) error {
	enc := json.NewEncoder(c.Response())
	return enc.Encode(i)
}

func (j *CustomJSONSerializer) Deserialize(c echo.Context, i interface{}) error {
	dec := json.NewDecoder(c.Request().Body)
	return dec.Decode(i)
}

func RunEchoServer(app *App, e *echo.Echo) {
	serverAddr := app.Config.GetServerAddr()
	app.Logger.Info().Msgf("app: Server Address: %s", serverAddr)

	// Start the server
	go func() {
		if app.Config.Server.Tls.Enabled {
			certFile := app.Config.Server.Tls.CertPath
			keyFile := app.Config.Server.Tls.KeyPath

			// Generate certs if they don't exist
			if err := generateSelfSignedCert(certFile, keyFile, app.Logger); err != nil {
				app.Logger.Fatal().Err(err).Msg("app: Could not generate TLS certificates")
			}

			app.Logger.Info().Msg("app: Starting server with TLS enabled")
			if err := e.StartTLS(serverAddr, certFile, keyFile); err != nil && !errors.Is(err, http.ErrServerClosed) {
				app.Logger.Fatal().Err(err).Msg("app: Could not start TLS server")
			}
		} else {
			if err := e.Start(serverAddr); err != nil && !errors.Is(err, http.ErrServerClosed) {
				app.Logger.Fatal().Err(err).Msg("app: Could not start server")
			}
		}
	}()

	time.Sleep(100 * time.Millisecond)
	app.Logger.Info().Msg("app: Seanime started at " + app.Config.GetServerURI())
}
