package image_downloader

import (
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"seanime/internal/util"
	"seanime/internal/util/netproxy"
)

func TestImageDownloadClientUsesConfiguredProxy(t *testing.T) {
	require.NoError(t, netproxy.Set("http://127.0.0.1:10808"))
	t.Cleanup(func() { _ = netproxy.Set("") })

	req, err := http.NewRequest(http.MethodGet, "https://example.com/image.jpg", nil)
	require.NoError(t, err)

	transport := imageDownloadClient.Transport.(*http.Transport)
	proxyURL, err := transport.Proxy(req)
	require.NoError(t, err)
	require.NotNil(t, proxyURL)
	require.Equal(t, "127.0.0.1:10808", proxyURL.Host)
}

func newImageTestServer(t *testing.T, attempts map[string]int, mutex *sync.Mutex, failUntil int) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		attempts[r.URL.Path]++
		attempt := attempts[r.URL.Path]
		mutex.Unlock()

		if attempt <= failUntil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "image/png")
		if err := png.Encode(w, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
			t.Errorf("failed to encode image: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestImageDownloaderRetriesTransientFailure(t *testing.T) {
	oldDelay := imageDownloadRetryDelay
	imageDownloadRetryDelay = time.Millisecond
	t.Cleanup(func() { imageDownloadRetryDelay = oldDelay })

	attempts := make(map[string]int)
	mutex := &sync.Mutex{}
	server := newImageTestServer(t, attempts, mutex, 1)
	url := server.URL + "/transient"

	id := NewImageDownloader(t.TempDir(), util.NewLogger())
	require.NoError(t, id.DownloadImages([]string{url}))

	mutex.Lock()
	require.Equal(t, 2, attempts["/transient"])
	mutex.Unlock()

	filename, ok := id.GetImageFilenameByUrl(url)
	require.True(t, ok)
	require.FileExists(t, filepath.Join(id.downloadDir, filename))
}

func TestImageDownloaderPersistsPartialProgressAndRetriesMissingFile(t *testing.T) {
	oldDelay := imageDownloadRetryDelay
	imageDownloadRetryDelay = time.Millisecond
	t.Cleanup(func() { imageDownloadRetryDelay = oldDelay })

	attempts := make(map[string]int)
	mutex := &sync.Mutex{}
	server := newImageTestServer(t, attempts, mutex, 0)
	failingServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		attempts["/failing"]++
		mutex.Unlock()
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(failingServer.Close)

	dir := t.TempDir()
	okURL := server.URL + "/ok"
	failingURL := failingServer.URL + "/failing"

	id := NewImageDownloader(dir, util.NewLogger())
	require.Error(t, id.DownloadImages([]string{okURL, failingURL}))

	mutex.Lock()
	require.Equal(t, 1, attempts["/ok"])
	require.Equal(t, imageDownloadMaxAttempts, attempts["/failing"])
	mutex.Unlock()

	filename, ok := id.GetImageFilenameByUrl(okURL)
	require.True(t, ok)
	require.FileExists(t, filepath.Join(dir, filename))

	id = NewImageDownloader(dir, util.NewLogger())
	require.NoError(t, id.DownloadImages([]string{okURL, server.URL + "/ok"}))

	mutex.Lock()
	require.Equal(t, 1, attempts["/ok"])
	mutex.Unlock()

	require.NoError(t, os.Remove(filepath.Join(dir, filename)))
	id = NewImageDownloader(dir, util.NewLogger())
	require.NoError(t, id.DownloadImages([]string{okURL}))

	mutex.Lock()
	require.Equal(t, 2, attempts["/ok"])
	mutex.Unlock()
}

func TestImageDownloaderDoesNotFailOnEmptyRegistry(t *testing.T) {
	attempts := make(map[string]int)
	mutex := &sync.Mutex{}
	server := newImageTestServer(t, attempts, mutex, 0)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, RegistryFilename), []byte("{}"), 0644))

	id := NewImageDownloader(dir, util.NewLogger())
	require.NoError(t, id.DownloadImages([]string{fmt.Sprintf("%s/ok", server.URL)}))
}
