package torrin

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"seanime/internal/debrid/debrid"
	"seanime/internal/util"
	"testing"

	"github.com/stretchr/testify/require"
)

func newTestProvider(t *testing.T) (*Torrin, *httptest.Server) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer tr_test", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"id":"user"}`))
	})
	mux.HandleFunc("/api/add", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		require.Equal(t, "magnet:?xt=urn:btih:abc", string(body))
		_, _ = w.Write([]byte(`{
			"id":"job-1","info_hash":"abc","name":"Show","status":"downloading","progress":0.5,"created_at":"2026-01-01T00:00:00Z",
			"files":[{"index":0,"name":"Show - 01.mkv","size":100},{"index":1,"name":"Show - 02.mkv","size":200}],
			"stream_urls":[{"file_name":"Show - 01.mkv","size":100,"signed_url":"https://stream/1"},{"file_name":"Show - 02.mkv","size":200,"signed_url":"https://stream/2"}]
		}`))
	})
	mux.HandleFunc("/api/jobs/job-1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			_, _ = w.Write([]byte(`true`))
			return
		}
		_, _ = w.Write([]byte(`{
			"id":"job-1","info_hash":"abc","name":"Show","status":"complete","progress":1,"created_at":"2026-01-01T00:00:00Z",
			"files":[{"index":0,"name":"Show - 01.mkv","size":100},{"index":1,"name":"Show - 02.mkv","size":200}],
			"stream_urls":[{"file_name":"Show - 01.mkv","size":100,"signed_url":"https://stream/1"},{"file_name":"Show - 02.mkv","size":200,"signed_url":"https://stream/2"}]
		}`))
	})
	mux.HandleFunc("/api/jobs", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"job-1","info_hash":"abc","name":"Show","status":"complete","progress":1,"created_at":"2026-01-01T00:00:00Z","files":[{"index":0,"name":"Show - 01.mkv","size":100}],"stream_urls":[{"file_name":"Show - 01.mkv","signed_url":"https://stream/1"}]}]`))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	logger := util.NewLogger()
	provider := NewTorrin(logger, server.URL).(*Torrin)
	return provider, server
}

func TestTorrinProvider(t *testing.T) {
	provider, _ := newTestProvider(t)
	require.NoError(t, provider.Authenticate("tr_test"))

	id, err := provider.AddTorrent(debrid.AddTorrentOptions{MagnetLink: "magnet:?xt=urn:btih:abc"})
	require.NoError(t, err)
	require.Equal(t, "job-1", id)

	item, err := provider.GetTorrent(id)
	require.NoError(t, err)
	require.Equal(t, "Show", item.Name)
	require.Equal(t, debrid.TorrentItemStatusCompleted, item.Status)
	require.True(t, item.IsReady)
	require.Len(t, item.Files, 2)

	streamURL, err := provider.GetTorrentStreamUrl(context.Background(), debrid.StreamTorrentOptions{ID: id, FileId: "1"}, nil)
	require.NoError(t, err)
	require.Equal(t, "https://stream/2", streamURL)

	list, err := provider.GetTorrents()
	require.NoError(t, err)
	require.Len(t, list, 1)

	require.NoError(t, provider.DeleteTorrent(id))
}

func TestTorrinAuthenticateRequiresServerURL(t *testing.T) {
	provider := NewTorrin(util.NewLogger(), "").(*Torrin)
	require.Error(t, provider.Authenticate("tr_test"))
}
