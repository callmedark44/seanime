package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/require"
)

func TestRewriteCoverURLs(t *testing.T) {
	root := map[string]any{
		"lists": []any{
			map[string]any{
				"entries": []any{
					map[string]any{
						"media": map[string]any{
							"id": float64(21),
							"coverImage": map[string]any{
								"extraLarge": "https://s4.anilist.co/file/anilistcdn/media/manga/cover/large/b21.jpg",
								"large":      "https://s4.anilist.co/file/anilistcdn/media/manga/cover/medium/b21.jpg",
								"color":      "#ff0000",
							},
							"avatar": map[string]any{
								"large": "https://s4.anilist.co/file/anilistcdn/user/avatar/large-default.jpg",
							},
						},
					},
				},
			},
		},
	}

	rewriteCoverURLs(root, "http://192.168.1.10:43211", func(string) string { return "&token=tok123" })

	media := root["lists"].([]any)[0].(map[string]any)["entries"].([]any)[0].(map[string]any)["media"].(map[string]any)
	cover := media["coverImage"].(map[string]any)
	require.True(t, strings.HasPrefix(cover["extraLarge"].(string),
		"http://192.168.1.10:43211/api/v1/image-proxy?url=https%3A%2F%2Fs4.anilist.co"))
	require.True(t, strings.HasPrefix(cover["large"].(string),
		"http://192.168.1.10:43211/api/v1/image-proxy?url="))
	require.True(t, strings.HasSuffix(cover["extraLarge"].(string), "&token=tok123"))
	// Non-cover maps (avatar: no extraLarge key) stay untouched.
	require.Equal(t, "https://s4.anilist.co/file/anilistcdn/user/avatar/large-default.jpg",
		media["avatar"].(map[string]any)["large"])

	// Idempotent: a second pass does not double-proxy.
	before := cover["extraLarge"]
	rewriteCoverURLs(root, "http://192.168.1.10:43211", func(string) string { return "&token=tok123" })
	require.Equal(t, before, cover["extraLarge"])
}

func TestProxyMangaCoverURLsViaContext(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/manga/collection", nil)
	req.Host = "192.168.1.10:43211"
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	payload := map[string]any{
		"media": map[string]any{
			"coverImage": map[string]any{"extraLarge": "https://s4.anilist.co/x.jpg"},
		},
	}
	out := (&Handler{}).proxyMangaCoverURLs(c, payload).(map[string]any)
	cover := out["media"].(map[string]any)["coverImage"].(map[string]any)
	require.Equal(t, "http://192.168.1.10:43211/api/v1/image-proxy?url=https%3A%2F%2Fs4.anilist.co%2Fx.jpg",
		cover["extraLarge"])
	// Original payload untouched (cached structs stay clean).
	require.Equal(t, "https://s4.anilist.co/x.jpg",
		payload["media"].(map[string]any)["coverImage"].(map[string]any)["extraLarge"])
}
