package handlers

import (
	"strconv"
	"testing"

	"seanime/internal/library/anime"

	"github.com/stretchr/testify/require"
)

func manualMatchFile(ep int) *anime.LocalFile {
	return &anime.LocalFile{
		Name: "file-" + strconv.Itoa(ep) + ".mkv",
		Metadata: &anime.LocalFileMetadata{
			Episode:      ep,
			AniDBEpisode: strconv.Itoa(ep),
			Type:         anime.LocalFileTypeMain,
		},
	}
}

func episodesOf(lfs []*anime.LocalFile) []int {
	out := make([]int, 0, len(lfs))
	for _, lf := range lfs {
		out = append(out, lf.Metadata.Episode)
	}
	return out
}

func TestNormalizeManualMatchEpisodes(t *testing.T) {
	t.Run("absolute block overflowing a 7-episode entry shifts to 1-7", func(t *testing.T) {
		lfs := []*anime.LocalFile{manualMatchFile(20), manualMatchFile(21), manualMatchFile(22), manualMatchFile(23), manualMatchFile(24), manualMatchFile(25), manualMatchFile(26)}
		normalizeManualMatchEpisodes(lfs, 7)
		require.Equal(t, []int{1, 2, 3, 4, 5, 6, 7}, episodesOf(lfs))
		require.Equal(t, "1", lfs[0].Metadata.AniDBEpisode)
		require.Equal(t, "7", lfs[6].Metadata.AniDBEpisode)
	})

	t.Run("lone episode 8 of 12 is untouched", func(t *testing.T) {
		lfs := []*anime.LocalFile{manualMatchFile(8)}
		normalizeManualMatchEpisodes(lfs, 12)
		require.Equal(t, []int{8}, episodesOf(lfs))
	})

	t.Run("block that would not fit after shifting is untouched", func(t *testing.T) {
		lfs := []*anime.LocalFile{manualMatchFile(20), manualMatchFile(30)}
		normalizeManualMatchEpisodes(lfs, 7)
		require.Equal(t, []int{20, 30}, episodesOf(lfs))
	})

	t.Run("numbers already starting at 1 are untouched", func(t *testing.T) {
		lfs := []*anime.LocalFile{manualMatchFile(1), manualMatchFile(2), manualMatchFile(9)}
		normalizeManualMatchEpisodes(lfs, 7)
		require.Equal(t, []int{1, 2, 9}, episodesOf(lfs))
	})

	t.Run("unknown total is untouched", func(t *testing.T) {
		lfs := []*anime.LocalFile{manualMatchFile(20)}
		normalizeManualMatchEpisodes(lfs, 0)
		require.Equal(t, []int{20}, episodesOf(lfs))
	})
}
