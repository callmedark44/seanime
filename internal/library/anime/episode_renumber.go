package anime

import "strconv"

// NormalizeEpisodeBlock renumbers a batch of files matched to one entry whose
// episode numbers overflow the entry's episode count (absolute numbering from
// a previous season, e.g. 20-26 for a 7-episode entry) by shifting the whole
// block down so it starts at 1. Blocks already within the count are untouched,
// so a lone ep 8 of 12 stays ep 8. Returns true if any file changed.
func NormalizeEpisodeBlock(lfs []*LocalFile, total int) bool {
	if total <= 0 {
		return false
	}
	minEp, maxEp := 0, 0
	for _, lf := range lfs {
		if lf.Metadata == nil || lf.Metadata.Type == LocalFileTypeSpecial || lf.Metadata.Type == LocalFileTypeNC {
			continue
		}
		ep := lf.Metadata.Episode
		if ep <= 0 {
			continue
		}
		if minEp == 0 || ep < minEp {
			minEp = ep
		}
		if ep > maxEp {
			maxEp = ep
		}
	}
	if maxEp <= total || minEp <= 1 || maxEp-(minEp-1) > total {
		return false
	}
	offset := minEp - 1
	for _, lf := range lfs {
		if lf.Metadata == nil || lf.Metadata.Episode <= 0 {
			continue
		}
		old := lf.Metadata.Episode
		lf.Metadata.Episode = old - offset
		if lf.Metadata.AniDBEpisode == strconv.Itoa(old) {
			lf.Metadata.AniDBEpisode = strconv.Itoa(lf.Metadata.Episode)
		}
	}
	return true
}
