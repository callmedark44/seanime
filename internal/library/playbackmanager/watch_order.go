package playbackmanager

import (
	"context"
	"path/filepath"
	"seanime/internal/database/db_bridge"
	"seanime/internal/library/anime"
)

// findNextEpisodeLF returns the next local file, honoring a watch-order.txt
// near the current file when one resolves, otherwise the next episode number
// within the same media.
func (pm *PlaybackManager) findNextEpisodeLF(entry *anime.LocalFileWrapperEntry, current *anime.LocalFile) (*anime.LocalFile, bool) {
	if lf, ok := pm.findCustomOrderAdjacent(current, true); ok {
		return lf, true
	}
	return entry.FindNextEpisode(current)
}

func (pm *PlaybackManager) findCustomOrderAdjacent(current *anime.LocalFile, next bool) (*anime.LocalFile, bool) {
	if current == nil || pm.Database == nil {
		return nil, false
	}
	rootDir, lines, ok := anime.FindWatchOrderFile([]string{filepath.Dir(current.GetPath())})
	if !ok {
		return nil, false
	}
	lfs, _, err := db_bridge.GetLocalFiles(pm.Database)
	if err != nil {
		return nil, false
	}
	pool := anime.WatchOrderPoolFiles(lfs, rootDir)

	// Bare-numbered filenames carry no titles; enrich with AniList episode
	// titles (same source the entry handler uses) so matching is consistent.
	titlesByPath := make(map[string][]string)
	if pm.animeCollection.IsPresent() && !pm.platformRef.IsAbsent() && !pm.metadataProviderRef.IsAbsent() {
		seenMedia := make(map[int]bool)
		for _, lf := range pool {
			if seenMedia[lf.MediaId] {
				continue
			}
			seenMedia[lf.MediaId] = true
			entry, err := anime.NewEntry(context.Background(), &anime.NewEntryOptions{
				MediaId:             lf.MediaId,
				LocalFiles:          lfs,
				AnimeCollection:     pm.animeCollection.MustGet(),
				PlatformRef:         pm.platformRef,
				MetadataProviderRef: pm.metadataProviderRef,
			})
			if err != nil {
				continue
			}
			for path, titles := range anime.CandidateTitlesFromEntry(entry) {
				titlesByPath[path] = titles
			}
		}
	}

	candidates := make([]*anime.WatchOrderCandidate, 0, len(pool))
	for _, lf := range pool {
		candidates = append(candidates, &anime.WatchOrderCandidate{
			LocalFile: lf,
			Titles:    titlesByPath[lf.GetPath()],
		})
	}
	resolved := anime.ResolveWatchOrder(lines, candidates)
	for i, ep := range resolved {
		if ep.Path != current.GetPath() {
			continue
		}
		idx := i + 1
		if !next {
			idx = i - 1
		}
		if idx < 0 || idx >= len(resolved) {
			return nil, false
		}
		for _, lf := range pool {
			if lf.GetPath() == resolved[idx].Path {
				return lf, true
			}
		}
		return nil, false
	}
	return nil, false
}
