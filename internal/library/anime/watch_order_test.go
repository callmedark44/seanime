package anime

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func watchOrderTestFile(mediaId, ep int, title string) *LocalFile {
	return &LocalFile{
		Path:     filepath.Join("/anime/Haruhi", title+".mkv"),
		Name:     title + ".mkv",
		MediaId:  mediaId,
		Metadata: &LocalFileMetadata{Episode: ep, Type: LocalFileTypeMain},
		ParsedData: &LocalFileParsedData{
			EpisodeTitle: title,
		},
	}
}

func TestResolveWatchOrderCrossMedia(t *testing.T) {
	lines := []string{
		"1–6 The Melancholy of Haruhi Suzumiya I–VI",
		"7 The Boredom of Haruhi Suzumiya",
		"29 The Disappearance of Haruhi Suzumiya",
		"not a real episode",
	}

	candidates := make([]*WatchOrderCandidate, 0)
	for i, roman := range []string{"I", "II", "III", "IV", "V", "VI"} {
		lf := watchOrderTestFile(101, i+1, "The Melancholy of Haruhi Suzumiya "+roman)
		candidates = append(candidates, &WatchOrderCandidate{LocalFile: lf})
	}
	// Movie episode lives under a different media id, episode number 1.
	movie := watchOrderTestFile(103, 1, "The Disappearance of Haruhi Suzumiya")
	candidates = append(candidates,
		&WatchOrderCandidate{LocalFile: watchOrderTestFile(101, 7, "The Boredom of Haruhi Suzumiya")},
		&WatchOrderCandidate{LocalFile: movie},
	)

	resolved := ResolveWatchOrder(lines, candidates)
	require.Len(t, resolved, 8)
	require.Equal(t, 101, resolved[0].MediaId)
	require.Equal(t, 1, resolved[0].EpisodeNumber)
	require.Equal(t, "The Melancholy of Haruhi Suzumiya VI", resolved[5].Title)
	require.Equal(t, 103, resolved[7].MediaId)
	require.Equal(t, movie.Path, resolved[7].Path)
}

func TestResolveWatchOrderMatchesFilename(t *testing.T) {
	lf := &LocalFile{
		Path:     "/anime/Show/[Group] Show - 12 - Endless Eight III [1080p].mkv",
		Name:     "[Group] Show - 12 - Endless Eight III [1080p].mkv",
		MediaId:  55,
		Metadata: &LocalFileMetadata{Episode: 12, Type: LocalFileTypeMain},
	}
	resolved := ResolveWatchOrder([]string{"Endless Eight III"}, []*WatchOrderCandidate{{LocalFile: lf}})
	require.Len(t, resolved, 1)
	require.Equal(t, lf.Path, resolved[0].Path)
}

func TestResolveWatchOrderBareNumberFiles(t *testing.T) {
	mk := func(name string, ep int, title string) *WatchOrderCandidate {
		return &WatchOrderCandidate{
			LocalFile: &LocalFile{
				Path:     "/anime/Haruhi/" + name,
				Name:     name,
				MediaId:  4382,
				Metadata: &LocalFileMetadata{Episode: ep, Type: LocalFileTypeMain},
			},
			Titles: []string{title},
		}
	}
	candidates := []*WatchOrderCandidate{
		mk("1.mkv", 1, "The Adventures of Mikuru Asahina Episode 00"),
		mk("20.mkv", 20, "The Sigh of Haruhi Suzumiya I"),
		mk("7.mkv", 7, "Bamboo Leaf Rhapsody"),
	}
	resolved := ResolveWatchOrder([]string{
		"1 The Melancholy of Haruhi Suzumiya I",
		"7 The Boredom of Haruhi Suzumiya",
		"20 The Sigh of Haruhi Suzumiya I",
	}, candidates)
	require.Len(t, resolved, 3)
	require.Equal(t, "1.mkv", filepath.Base(resolved[0].Path))
	require.Equal(t, "7.mkv", filepath.Base(resolved[1].Path))
	require.Equal(t, "20.mkv", filepath.Base(resolved[2].Path))
}

func TestWatchOrderPoolFilesPrefersDirectFiles(t *testing.T) {
	root := "/anime/Haruhi"
	direct := watchOrderTestFile(101, 1, "Main")

	ona := watchOrderTestFile(5118, 1, "Haruhi-chan Episode 01")
	ona.Path = filepath.Join(root, "ONA", "Haruhi-chan Episode 01.mkv")

	pool := WatchOrderPoolFiles([]*LocalFile{direct, ona}, root)
	require.Len(t, pool, 1)
	require.Equal(t, direct.Path, pool[0].Path)
}

func TestFindWatchOrderFileInParentDir(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "Season 1")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "watch-order.txt"), []byte("1 First\n\n# comment\n2 Second\n"), 0o644))

	dir, lines, ok := FindWatchOrderFile([]string{sub})
	require.True(t, ok)
	require.Equal(t, root, dir)
	require.Equal(t, []string{"1 First", "2 Second"}, lines)
}
