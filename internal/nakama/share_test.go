package nakama

import (
	"seanime/internal/library/anime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFindNextNakamaLocalFile(t *testing.T) {
	files := []*anime.LocalFile{
		{Path: "/Anime/Show/03.mkv", Metadata: &anime.LocalFileMetadata{Episode: 3, AniDBEpisode: "3", Type: anime.LocalFileTypeMain}},
		{Path: "/Anime/Show/01.mkv", Metadata: &anime.LocalFileMetadata{Episode: 1, AniDBEpisode: "1", Type: anime.LocalFileTypeMain}},
		{Path: "/Anime/Show/OP1.mkv", Metadata: &anime.LocalFileMetadata{Episode: 1, AniDBEpisode: "OP1", Type: anime.LocalFileTypeNC}},
		{Path: "/Anime/Show/02.mkv", Metadata: &anime.LocalFileMetadata{Episode: 2, AniDBEpisode: "2", Type: anime.LocalFileTypeMain}},
	}

	next, found := findNextNakamaLocalFile(files, "/Anime/Show/01.mkv")
	require.True(t, found)
	require.Equal(t, "/Anime/Show/02.mkv", next.Path)

	next, found = findNextNakamaLocalFile(files, "/Anime/Show/02.mkv")
	require.True(t, found)
	require.Equal(t, "/Anime/Show/03.mkv", next.Path)

	_, found = findNextNakamaLocalFile(files, "/Anime/Show/03.mkv")
	require.False(t, found)

	_, found = findNextNakamaLocalFile(files, "/Anime/Show/missing.mkv")
	require.False(t, found)
}
