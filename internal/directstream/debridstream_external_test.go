package directstream

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"seanime/internal/api/metadata"
	"seanime/internal/api/metadata_provider"
	"seanime/internal/testmocks"
	"seanime/internal/util"

	"github.com/samber/mo"
	"github.com/stretchr/testify/require"
)

func TestPlayDebridStreamForExternalServesProxyURL(t *testing.T) {
	payload := []byte("abcdef")
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodHead:
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			require.Equal(t, "bytes=0-2", r.Header.Get("Range"))
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-2/%d", len(payload)))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[:3])
		default:
			t.Fatalf("unexpected method: %s", r.Method)
		}
	}))
	defer cdn.Close()

	metadataProvider := testmocks.NewFakeMetadataProviderBuilder().
		WithAnimeMetadata(200, &metadata.AnimeMetadata{
			Episodes: map[string]*metadata.EpisodeMetadata{
				"1": {Episode: "1"},
			},
			Mappings: &metadata.AnimeMappings{},
		}).
		Build()

	manager := &Manager{
		Logger:              util.NewLogger(),
		metadataProviderRef: util.NewRef[metadata_provider.Provider](metadataProvider),
		playbackCtx:         context.Background(),
		serverURLFunc:       func() string { return "http://127.0.0.1:43211" },
		currentStream:       mo.None[Stream](),
	}
	t.Cleanup(func() { manager.unloadStream() })

	info, err := manager.PlayDebridStreamForExternal("", PlayDebridStreamOptions{
		StreamUrl:    cdn.URL,
		Media:        testmocks.NewBaseAnimeBuilder(200, "Test Anime").WithEpisodes(1).Build(),
		AnidbEpisode: "1",
	})
	require.NoError(t, err)
	require.NotEmpty(t, info.ID)

	streamURL := manager.ResolveStreamURL(info.StreamURL, "")
	require.Contains(t, streamURL, "http://127.0.0.1:43211/api/v1/directstream/stream?id="+info.ID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/directstream/stream?id="+info.ID, nil)
	req.Header.Set("Range", "bytes=0-2")
	rec := httptest.NewRecorder()
	manager.getStreamHandler().ServeHTTP(rec, req)

	require.Equal(t, http.StatusPartialContent, rec.Code)
	require.Equal(t, "abc", rec.Body.String())
}
