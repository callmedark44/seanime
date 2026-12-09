package db

import (
	"seanime/internal/util"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMangaAutoDownloadEntries(t *testing.T) {
	logger := util.NewLogger()
	database, err := NewDatabase(t.TempDir(), "manga_auto_download_test", logger)
	require.NoError(t, err)

	require.NoError(t, database.AddMangaAutoDownloadEntry(101))
	require.NoError(t, database.AddMangaAutoDownloadEntry(101))
	require.NoError(t, database.AddMangaAutoDownloadEntry(202))

	entries, err := database.GetMangaAutoDownloadEntries()
	require.NoError(t, err)
	require.Len(t, entries, 2)
	require.Equal(t, 101, entries[0].MediaID)
	require.Equal(t, 202, entries[1].MediaID)

	require.NoError(t, database.UpdateMangaAutoDownloadBaseline(101, 12.5))
	entries, err = database.GetMangaAutoDownloadEntries()
	require.NoError(t, err)
	require.Equal(t, 12.5, entries[0].BaselineChapter)
	require.True(t, entries[0].BaselineSet)

	require.NoError(t, database.DeleteMangaAutoDownloadEntry(101))
	entries, err = database.GetMangaAutoDownloadEntries()
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, 202, entries[0].MediaID)
}
