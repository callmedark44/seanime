package continuity

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestUpdateMangaHistoryItemPreservesTimeAdded(t *testing.T) {
	manager, _ := newHistoryTestManager(t)
	originalTime := time.Now().Add(-2 * time.Hour)

	require.NoError(t, manager.fileCacher.Set(*manager.mangaHistoryFileCacheBucket, "42", &MangaHistoryItem{
		MediaId:     42,
		Provider:    "comick",
		ChapterId:   "chapter-1",
		PageIndex:   3,
		TotalPages:  10,
		TimeAdded:   originalTime,
		TimeUpdated: originalTime,
	}))

	err := manager.UpdateMangaHistoryItem(&UpdateMangaHistoryItemOptions{
		MediaId:    42,
		Provider:   "comick",
		ChapterId:  "chapter-2",
		PageIndex:  5,
		TotalPages: 20,
	})
	require.NoError(t, err)

	response := manager.GetMangaHistoryItem(42)
	require.True(t, response.Found)
	require.NotNil(t, response.Item)
	require.Equal(t, "chapter-2", response.Item.ChapterId)
	require.Equal(t, 5, response.Item.PageIndex)
	require.True(t, response.Item.TimeAdded.Equal(originalTime))
	require.True(t, response.Item.TimeUpdated.After(originalTime))
}

func TestTrimMangaHistoryItemsRemovesOldestItem(t *testing.T) {
	manager, cacher := newHistoryTestManager(t)
	baseTime := time.Now().Add(-time.Hour)

	for mediaID := 1; mediaID <= MaxMangaHistoryItems+1; mediaID++ {
		err := cacher.Set(*manager.mangaHistoryFileCacheBucket, strconv.Itoa(mediaID), &MangaHistoryItem{
			MediaId:     mediaID,
			Provider:    "comick",
			ChapterId:   "chapter-1",
			PageIndex:   1,
			TotalPages:  10,
			TimeAdded:   baseTime.Add(time.Duration(mediaID) * time.Minute),
			TimeUpdated: baseTime.Add(time.Duration(mediaID) * time.Minute),
		})
		require.NoError(t, err)
	}

	require.NoError(t, manager.trimMangaHistoryItems())

	response := manager.GetMangaHistoryItem(1)
	require.False(t, response.Found)
	require.True(t, manager.GetMangaHistoryItem(MaxMangaHistoryItems+1).Found)
	require.Len(t, manager.GetMangaHistory(), MaxMangaHistoryItems)
}

func TestUpdateMangaHistoryItemRejectsInvalidInput(t *testing.T) {
	manager, _ := newHistoryTestManager(t)

	require.Error(t, manager.UpdateMangaHistoryItem(&UpdateMangaHistoryItemOptions{MediaId: 0, Provider: "comick", ChapterId: "a"}))
	require.Error(t, manager.UpdateMangaHistoryItem(&UpdateMangaHistoryItemOptions{MediaId: 1, Provider: "", ChapterId: "a"}))
	require.Error(t, manager.UpdateMangaHistoryItem(&UpdateMangaHistoryItemOptions{MediaId: 1, Provider: "comick", ChapterId: ""}))
	require.Error(t, manager.UpdateMangaHistoryItem(&UpdateMangaHistoryItemOptions{MediaId: 1, Provider: "comick", ChapterId: "a", PageIndex: -1}))
}
