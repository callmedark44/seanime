package manga

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"seanime/internal/database/models"
	"seanime/internal/events"
	hibikemanga "seanime/internal/extension/hibike/manga"
	"seanime/internal/testutil"
	"seanime/internal/util"

	"github.com/goccy/go-json"
	"github.com/stretchr/testify/require"
)

func TestDownloaderStartResumesPendingQueue(t *testing.T) {
	env := testutil.NewTestEnv(t)
	database := env.NewDatabase("manga_downloader_resume")
	repository := NewTestRepositoryWithEnv(env, database)

	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	require.NoError(t, png.Encode(&buf, img))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(buf.Bytes())
	}))
	defer server.Close()

	pages, err := json.Marshal([]*hibikemanga.ChapterPage{{Index: 0, URL: server.URL + "/page.png"}})
	require.NoError(t, err)
	require.NoError(t, database.InsertChapterDownloadQueueItem(&models.ChapterDownloadQueueItem{
		Provider:      "test-provider",
		MediaID:       1,
		ChapterID:     "chapter-1",
		ChapterNumber: "1",
		PageData:      pages,
		Status:        "not_started",
	}))

	downloader := NewDownloader(&NewDownloaderOptions{
		Database:       database,
		Logger:         env.Logger(),
		WSEventManager: events.NewMockWSEventManager(env.Logger()),
		DownloadDir:    env.MustMkdir("downloads"),
		Repository:     repository,
		IsOfflineRef:   util.NewRef(false),
		// The image proxy blocks private addresses, so serve the test image directly.
		ImageFetcher: func(url string, headers map[string]string) ([]byte, error) {
			return buf.Bytes(), nil
		},
	})

	downloader.Start()

	require.Eventually(t, func() bool {
		queue, err := database.GetChapterDownloadQueue()
		return err == nil && len(queue) == 0
	}, 20*time.Second, 100*time.Millisecond)
}
