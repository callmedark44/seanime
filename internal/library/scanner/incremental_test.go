package scanner

import (
	"testing"

	"seanime/internal/library/anime"
	"seanime/internal/util"

	"github.com/stretchr/testify/assert"
)

func TestSkippedLocalFilesIncremental(t *testing.T) {
	matched := &anime.LocalFile{Path: "/lib/matched.mkv", MediaId: 1}
	unmatched := &anime.LocalFile{Path: "/lib/unmatched.mkv", MediaId: 0}
	missing := &anime.LocalFile{Path: "/lib/missing.mkv", MediaId: 2}
	locked := &anime.LocalFile{Path: "/lib/locked.mkv", MediaId: 3, Locked: true}
	ignored := &anime.LocalFile{Path: "/lib/ignored.mkv", MediaId: 4, Ignored: true}

	paths := map[string]struct{}{
		util.NormalizePath(matched.Path):   {},
		util.NormalizePath(unmatched.Path): {},
		util.NormalizePath(locked.Path):    {},
		util.NormalizePath(ignored.Path):   {},
	}

	t.Run("incremental reuses matched present files only", func(t *testing.T) {
		scn := &Scanner{
			ExistingLocalFiles: []*anime.LocalFile{matched, unmatched, missing, locked, ignored},
			Incremental:        true,
			SkipLockedFiles:    true,
			SkipIgnoredFiles:   true,
		}

		skipped := scn.skippedLocalFiles(paths)

		assert.Contains(t, skipped, matched.GetNormalizedPath())
		assert.Contains(t, skipped, locked.GetNormalizedPath())
		assert.Contains(t, skipped, ignored.GetNormalizedPath())
		assert.NotContains(t, skipped, unmatched.GetNormalizedPath(), "unmatched files must be re-scanned")
		assert.NotContains(t, skipped, missing.GetNormalizedPath(), "files not present on disk must not be reused")
	})

	t.Run("non-incremental does not reuse matched files", func(t *testing.T) {
		scn := &Scanner{
			ExistingLocalFiles: []*anime.LocalFile{matched},
			Incremental:        false,
			SkipLockedFiles:    true,
			SkipIgnoredFiles:   true,
		}

		skipped := scn.skippedLocalFiles(paths)

		assert.NotContains(t, skipped, matched.GetNormalizedPath())
	})
}
