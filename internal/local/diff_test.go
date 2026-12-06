package local

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/samber/mo"
	"github.com/stretchr/testify/require"
	"seanime/internal/api/anilist"
	"seanime/internal/util"
)

func newDiffAnimeCollection(entry *anilist.AnimeListEntry) *anilist.AnimeCollection {
	return &anilist.AnimeCollection{
		MediaListCollection: &anilist.AnimeCollection_MediaListCollection{
			Lists: []*anilist.AnimeCollection_MediaListCollection_Lists{
				{
					Status:  entry.Status,
					Entries: []*anilist.AnimeCollection_MediaListCollection_Lists_Entries{entry},
				},
			},
		},
	}
}

func newDiffMangaCollection(entry *anilist.MangaListEntry) *anilist.MangaCollection {
	return &anilist.MangaCollection{
		MediaListCollection: &anilist.MangaCollection_MediaListCollection{
			Lists: []*anilist.MangaCollection_MediaListCollection_Lists{
				{
					Status:  entry.Status,
					Entries: []*anilist.MangaCollection_MediaListCollection_Lists_Entries{entry},
				},
			},
		},
	}
}

func TestGetAnimeDiffsRetriesMissingSnapshotImages(t *testing.T) {
	entry := &anilist.AnimeListEntry{
		ID:     1,
		Media:  &anilist.BaseAnime{ID: 1},
		Status: new(anilist.MediaListStatusCurrent),
	}
	collection := newDiffAnimeCollection(entry)
	assetsDir := t.TempDir()
	snapshot := &AnimeSnapshot{
		MediaId:         1,
		BannerImagePath: "banner.jpg",
		CoverImagePath:  "cover.jpg",
		ReferenceKey:    GetAnimeReferenceKey(entry.Media, nil),
	}
	opts := GetAnimeDiffOptions{
		Collection:      collection,
		LocalCollection: mo.Some(collection),
		TrackedAnime:    map[int]*TrackedMedia{1: {MediaId: 1}},
		Snapshots:       map[int]*AnimeSnapshot{1: snapshot},
		AssetsDir:       assetsDir,
	}

	diffs := (&Diff{Logger: util.NewLogger()}).GetAnimeDiffs(opts)
	require.Equal(t, DiffTypeMissing, diffs[1].DiffType)

	require.NoError(t, os.MkdirAll(filepath.Join(assetsDir, "1"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(assetsDir, "1", "banner.jpg"), []byte("x"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(assetsDir, "1", "cover.jpg"), []byte("x"), 0644))

	diffs = (&Diff{Logger: util.NewLogger()}).GetAnimeDiffs(opts)
	require.Empty(t, diffs)
}

func TestGetMangaDiffsRetriesMissingSnapshotImages(t *testing.T) {
	entry := &anilist.MangaListEntry{
		ID:     1,
		Media:  &anilist.BaseManga{ID: 1},
		Status: new(anilist.MediaListStatusCurrent),
	}
	collection := newDiffMangaCollection(entry)
	assetsDir := t.TempDir()
	snapshot := &MangaSnapshot{
		MediaId:         1,
		BannerImagePath: "banner.jpg",
		CoverImagePath:  "cover.jpg",
		ReferenceKey:    GetMangaReferenceKey(entry.Media, nil),
	}
	opts := GetMangaDiffOptions{
		Collection:      collection,
		LocalCollection: mo.Some(collection),
		TrackedManga:    map[int]*TrackedMedia{1: {MediaId: 1}},
		Snapshots:       map[int]*MangaSnapshot{1: snapshot},
		AssetsDir:       assetsDir,
	}

	diffs := (&Diff{Logger: util.NewLogger()}).GetMangaDiffs(opts)
	require.Equal(t, DiffTypeMissing, diffs[1].DiffType)

	require.NoError(t, os.MkdirAll(filepath.Join(assetsDir, "1"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(assetsDir, "1", "banner.jpg"), []byte("x"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(assetsDir, "1", "cover.jpg"), []byte("x"), 0644))

	diffs = (&Diff{Logger: util.NewLogger()}).GetMangaDiffs(opts)
	require.Empty(t, diffs)
}
