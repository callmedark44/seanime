package scanner

import (
	"fmt"
	"testing"

	"seanime/internal/api/anilist"
	"seanime/internal/library/anime"
	"seanime/internal/util"

	"github.com/stretchr/testify/require"
)

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

func formatPtr(f anilist.MediaFormat) *anilist.MediaFormat { return &f }

// Files of different Toradora entries live in the same folder; each file must
// match its own entry instead of everything landing on the TV series.
func TestMatcherSpinOffsInSameFolder(t *testing.T) {
	media := []*anime.NormalizedMedia{
		{
			ID:       4224,
			Title:    &anime.NormalizedMediaTitle{Romaji: strPtr("Toradora!"), English: strPtr("Toradora!"), UserPreferred: strPtr("Toradora!")},
			Episodes: intPtr(25),
			Format:   formatPtr(anilist.MediaFormatTv),
		},
		{
			ID:       6127,
			Title:    &anime.NormalizedMediaTitle{Romaji: strPtr("Toradora!: SOS!"), English: strPtr("Toradora!: SOS! Hurray for Foodies")},
			Episodes: intPtr(4),
			Format:   formatPtr(anilist.MediaFormatTvShort),
		},
		{
			ID:       11553,
			Title:    &anime.NormalizedMediaTitle{Romaji: strPtr("Toradora!: Bentou no Gokui"), English: strPtr("Toradora!: Bento Battle")},
			Episodes: intPtr(1),
			Format:   formatPtr(anilist.MediaFormatOva),
		},
	}

	folder := "/home/u/Anime/[HR] Toradora! (BD Batch + OVA + Specials) [1080p][HEVC][x265][10bit] HR-SR"
	paths := []string{
		folder + "/[HR] Toradora! 01 [1080p][x265].mkv",
		folder + "/[HR] Toradora! 02 [1080p][x265].mkv",
		folder + "/[HR] Toradora! SOS! 01 [1080p][x265].mkv",
		folder + "/[HR] Toradora! SOS! 02 [1080p][x265].mkv",
		folder + "/[HR] Toradora! OVA [1080p][x265].mkv",
	}
	expected := []int{4224, 4224, 6127, 6127, 11553}

	lfs := make([]*anime.LocalFile, 0, len(paths))
	for _, p := range paths {
		lfs = append(lfs, anime.NewLocalFile(p, "/home/u/Anime"))
	}

	mc := NewMediaContainer(&MediaContainerOptions{AllMedia: media})

	scanLogger, err := NewConsoleScanLogger()
	require.NoError(t, err)

	matcher := &Matcher{
		LocalFiles:     lfs,
		MediaContainer: mc,
		Logger:         util.NewLogger(),
		ScanLogger:     scanLogger,
		Threshold:      0.5,
	}

	require.NoError(t, matcher.MatchLocalFilesWithMedia())

	for i, lf := range lfs {
		require.Equal(t, expected[i], lf.MediaId, "file %s matched media %d, want %d", lf.Name, lf.MediaId, expected[i])
	}
}

// Same files matched against anime-offline-database titles/formats, where
// SOS/Bentou are SPECIAL entries and only match via synonyms.
func TestMatcherSpinOffsOfflineDBTitles(t *testing.T) {
	media := []*anime.NormalizedMedia{
		{ID: 4224, Title: &anime.NormalizedMediaTitle{Romaji: strPtr("Toradora!"), English: strPtr("Toradora!"), UserPreferred: strPtr("Toradora!")}, Episodes: intPtr(25), Format: formatPtr(anilist.MediaFormatTv)},
		{ID: 6127, Title: &anime.NormalizedMediaTitle{Romaji: strPtr("Toradora!: SOS! Kuishinbou Banbanzai"), English: strPtr("Toradora!: SOS! Kuishinbou Banbanzai"), UserPreferred: strPtr("Toradora!: SOS! Kuishinbou Banbanzai")}, Episodes: intPtr(4), Format: formatPtr(anilist.MediaFormatSpecial), Synonyms: []*string{strPtr("Toradora SOS!"), strPtr("Toradora!: SOS!"), strPtr("Toradora SOS! Hurray for Gourmands")}},
		{ID: 11553, Title: &anime.NormalizedMediaTitle{Romaji: strPtr("Toradora!: Bentou no Gokui"), English: strPtr("Toradora!: Bentou no Gokui"), UserPreferred: strPtr("Toradora!: Bentou no Gokui")}, Episodes: intPtr(1), Format: formatPtr(anilist.MediaFormatSpecial), Synonyms: []*string{strPtr("Toradora! Bento Battle"), strPtr("Toradora! Special"), strPtr("Toradora!: Bento Battle")}},
		{ID: 206729, Title: &anime.NormalizedMediaTitle{Romaji: strPtr("Toradora!: Ami no Monomane 150 Renpatsu!!"), English: strPtr("Toradora!: Ami no Monomane 150 Renpatsu!!"), UserPreferred: strPtr("Toradora!: Ami no Monomane 150 Renpatsu!!")}, Episodes: intPtr(1), Format: formatPtr(anilist.MediaFormatSpecial)},
	}
	folder := "/home/u/Anime/[HR] Toradora! (BD Batch + OVA + Specials) [1080p][HEVC][x265][10bit] HR-SR"
	paths := []string{
		folder + "/[HR] Toradora! 01 [1080p][x265].mkv",
		folder + "/[HR] Toradora! SOS! 01 [1080p][x265].mkv",
		folder + "/[HR] Toradora! SOS! 02 [1080p][x265].mkv",
		folder + "/[HR] Toradora! OVA [1080p][x265].mkv",
	}
	expected := []int{4224, 6127, 6127, 11553}
	lfs := make([]*anime.LocalFile, 0, len(paths))
	for _, p := range paths {
		lfs = append(lfs, anime.NewLocalFile(p, "/home/u/Anime"))
	}
	mc := NewMediaContainer(&MediaContainerOptions{AllMedia: media})
	scanLogger, err := NewConsoleScanLogger()
	require.NoError(t, err)
	matcher := &Matcher{LocalFiles: lfs, MediaContainer: mc, Logger: util.NewLogger(), ScanLogger: scanLogger, Threshold: 0.5}
	require.NoError(t, matcher.MatchLocalFilesWithMedia())
	for i, lf := range lfs {
		require.Equal(t, expected[i], lf.MediaId, "file %s matched media %d, want %d", lf.Name, lf.MediaId, expected[i])
	}
}

// A file numbered past a media's known episode count must not stay on that
// media when another cour/season of the same title can hold it.
func TestMatcherEpisodeCapacityBeatsPartPenalty(t *testing.T) {
	media := []*anime.NormalizedMedia{
		{ID: 180082, Title: &anime.NormalizedMediaTitle{Romaji: strPtr("Chitose-kun wa Ramune Bin no Naka"), English: strPtr("Chitose-kun wa Ramune Bin no Naka"), UserPreferred: strPtr("Chitose-kun wa Ramune Bin no Naka")}, Episodes: intPtr(13), Format: formatPtr(anilist.MediaFormatTv), Synonyms: []*string{strPtr("Chitose Is in the Ramune Bottle")}},
		{ID: 198727, Title: &anime.NormalizedMediaTitle{Romaji: strPtr("Chitose-kun wa Ramune Bin no Naka Part 2"), English: strPtr("Chitose-kun wa Ramune Bin no Naka Part 2"), UserPreferred: strPtr("Chitose-kun wa Ramune Bin no Naka Part 2")}, Episodes: intPtr(0), Format: formatPtr(anilist.MediaFormatTv), Synonyms: []*string{strPtr("Chitose Is in the Ramune Bottle Cour 2"), strPtr("Chitose Is in the Ramune Bottle Part 2")}},
	}

	folder := "/home/u/Anime/Chitose Is in the Ramune Bottle"
	lfs := make([]*anime.LocalFile, 0, 23)
	for i := 1; i <= 23; i++ {
		lfs = append(lfs, anime.NewLocalFile(fmt.Sprintf("%s/%d.mkv", folder, i), "/home/u/Anime"))
	}

	mc := NewMediaContainer(&MediaContainerOptions{AllMedia: media})
	matcher := &Matcher{LocalFiles: lfs, MediaContainer: mc, Logger: util.NewLogger(), Threshold: 0.5}
	require.NoError(t, matcher.MatchLocalFilesWithMedia())

	for i, lf := range lfs {
		expected := 180082
		if i >= 13 {
			expected = 198727
		}
		require.Equal(t, expected, lf.MediaId, "file %s matched media %d, want %d", lf.Name, lf.MediaId, expected)
	}
}

// The 2009 entry has 28 episodes; files past the 2006 entry's 14 episodes
// must move to it instead of staying on the shorter season.
func TestMatcherEpisodeCapacityMovesToLongerSeason(t *testing.T) {
	media := []*anime.NormalizedMedia{
		{ID: 849, Title: &anime.NormalizedMediaTitle{Romaji: strPtr("Suzumiya Haruhi no Yuuutsu"), English: strPtr("The Melancholy of Haruhi Suzumiya"), UserPreferred: strPtr("The Melancholy of Haruhi Suzumiya")}, Episodes: intPtr(14), Format: formatPtr(anilist.MediaFormatTv)},
		{ID: 4382, Title: &anime.NormalizedMediaTitle{Romaji: strPtr("Suzumiya Haruhi no Yuuutsu (2009)"), English: strPtr("The Melancholy of Haruhi Suzumiya (2009)"), UserPreferred: strPtr("The Melancholy of Haruhi Suzumiya (2009)")}, Episodes: intPtr(28), Format: formatPtr(anilist.MediaFormatTv), Synonyms: []*string{strPtr("Suzumiya Haruhi no Yuuutsu"), strPtr("The Melancholy of Haruhi Suzumiya")}},
	}

	folder := "/home/u/Anime/Suzumiya Haruhi no Yuuutsu 1080p BD - AceAres"
	lfs := make([]*anime.LocalFile, 0, 3)
	for _, ep := range []int{15, 23, 27} {
		lfs = append(lfs, anime.NewLocalFile(fmt.Sprintf("%s/%d.mkv", folder, ep), "/home/u/Anime"))
	}

	mc := NewMediaContainer(&MediaContainerOptions{AllMedia: media})
	matcher := &Matcher{LocalFiles: lfs, MediaContainer: mc, Logger: util.NewLogger(), Threshold: 0.5}
	require.NoError(t, matcher.MatchLocalFilesWithMedia())

	for _, lf := range lfs {
		require.Equal(t, 4382, lf.MediaId, "file %s matched media %d, want 4382", lf.Name, lf.MediaId)
	}
}
