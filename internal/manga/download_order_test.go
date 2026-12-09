package manga

import (
	"testing"

	"seanime/internal/database/models"
	"seanime/internal/testutil"

	"github.com/stretchr/testify/require"
)

func TestChapterDownloadQueueOrdersByChapterNumber(t *testing.T) {
	env := testutil.NewTestEnv(t)
	database := env.NewDatabase("manga_downloader_order")

	insert := func(mediaID int, chapterNumber string) {
		require.NoError(t, database.InsertChapterDownloadQueueItem(&models.ChapterDownloadQueueItem{
			Provider:      "test-provider",
			MediaID:       mediaID,
			ChapterID:     chapterNumber,
			ChapterNumber: chapterNumber,
			Status:        "not_started",
		}))
	}

	// Inserted out of order on purpose: media 1 must drain 1, 2, 10 before media 2.
	insert(1, "10")
	insert(1, "2")
	insert(1, "1")
	insert(2, "5")

	next := func() string {
		item, err := database.GetNextChapterDownloadQueueItem()
		require.NoError(t, err)
		require.NotNil(t, item)
		require.NoError(t, database.UpdateChapterDownloadQueueItemStatus(item.Provider, item.MediaID, item.ChapterID, "downloading"))
		require.NoError(t, database.DequeueChapterDownloadQueueItem(item.Provider, item.MediaID, item.ChapterID))
		return item.ChapterNumber
	}

	require.Equal(t, "1", next())
	require.Equal(t, "2", next())
	require.Equal(t, "10", next())
	require.Equal(t, "5", next())

	item, err := database.GetNextChapterDownloadQueueItem()
	require.NoError(t, err)
	require.Nil(t, item)
}
