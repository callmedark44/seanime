package manga

import (
	"testing"

	hibikemanga "seanime/internal/extension/hibike/manga"

	"github.com/stretchr/testify/require"
)

func TestSelectChaptersToAutoDownload(t *testing.T) {
	chapters := []*hibikemanga.ChapterDetails{
		{ID: "3", Chapter: "3"},
		{ID: "1", Chapter: "1"},
		{ID: "2", Chapter: "2"},
		{ID: "special", Chapter: "S1"},
		{ID: "2-dup", Chapter: "2"},
	}

	t.Run("takes chapters above a zero baseline", func(t *testing.T) {
		require.Len(t, selectChaptersToAutoDownload(chapters, 0), 3)
	})

	t.Run("takes every newly released chapter above the baseline", func(t *testing.T) {
		selected := selectChaptersToAutoDownload(chapters, 1)
		require.Len(t, selected, 2)
		require.Equal(t, "2", selected[0].ID)
		require.Equal(t, "3", selected[1].ID)
	})

	t.Run("returns nothing when up to date", func(t *testing.T) {
		require.Empty(t, selectChaptersToAutoDownload(chapters, 3))
	})

	t.Run("caps the number of downloads", func(t *testing.T) {
		many := make([]*hibikemanga.ChapterDetails, 0, 20)
		for i := 1; i <= 20; i++ {
			many = append(many, &hibikemanga.ChapterDetails{ID: string(rune('a' + i)), Chapter: string(rune('0'+i/10)) + string(rune('0'+i%10))})
		}
		selected := selectChaptersToAutoDownload(many, 1)
		require.Len(t, selected, maxMangaAutoDownloadPerRun)
	})
}

func TestGetExistingChapterNumbers(t *testing.T) {
	data := MediaDownloadData{
		Downloaded: ProviderDownloadMap{
			"provider": {{ChapterID: "a", ChapterNumber: "1"}, {ChapterID: "b", ChapterNumber: "2.5"}},
		},
		Queued: ProviderDownloadMap{
			"provider": {{ChapterID: "c", ChapterNumber: "3"}},
		},
	}
	require.ElementsMatch(t, []float64{1, 2.5, 3}, getExistingChapterNumbers(data))
}

func TestChapterNumberHelpers(t *testing.T) {
	require.Equal(t, 3.5, maxChapterNumber([]float64{1, 3.5, 2}))
	require.Equal(t, 0.0, maxChapterNumber(nil))
	require.Equal(t, 12.0, latestChapterNumber([]*hibikemanga.ChapterDetails{
		{Chapter: "9"}, {Chapter: "12"}, {Chapter: "S1"}, nil,
	}))
}
