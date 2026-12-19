package anime

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// WatchOrderData is the resolved custom watch order for a group of local files
// defined by a watch-order.txt (or watcher-order.txt) file placed in the
// anime's directory. Episodes may span multiple AniList media ids
// (seasons/movies) because matching happens on local files, not per-entry.
type (
	WatchOrderData struct {
		Id       string              `json:"id"` // Directory containing the watch order file
		Episodes []*WatchOrderEpisode `json:"episodes"`
	}

	WatchOrderEpisode struct {
		MediaId        int    `json:"mediaId"`
		EpisodeNumber  int    `json:"episodeNumber"`
		ProgressNumber int    `json:"progressNumber"`
		Title          string `json:"title"`
		MediaTitle     string `json:"mediaTitle"`
		MediaYear      int    `json:"mediaYear,omitempty"`
		Path           string `json:"path"`
		CoverImage     string `json:"coverImage"`
		BannerImage    string `json:"bannerImage"`
		EpisodeImage   string `json:"episodeImage,omitempty"`
		EpisodeSummary string `json:"episodeSummary,omitempty"`
	}

	// WatchOrderCandidate is a local file that can be matched by a watch order line.
	WatchOrderCandidate struct {
		LocalFile      *LocalFile
		Titles         []string // Extra episode titles (e.g. AniList titles), may be empty
		MediaTitle     string
		MediaYear      int
		CoverImage     string
		BannerImage    string
		EpisodeImage   string
		EpisodeSummary string
	}
)

var watchOrderFileNames = []string{"watch-order.txt", "watcher-order.txt"}

// FindWatchOrderFile looks for a watch order file in each given directory and
// its parent. Returns the containing directory, the non-empty lines and true.
func FindWatchOrderFile(dirs []string) (string, []string, bool) {
	seen := make(map[string]bool)
	for _, dir := range dirs {
		for _, candidate := range []string{dir, filepath.Dir(dir)} {
			candidate = filepath.Clean(candidate)
			if candidate == "." || seen[candidate] {
				continue
			}
			seen[candidate] = true
			for _, name := range watchOrderFileNames {
				data, err := os.ReadFile(filepath.Join(candidate, name))
				if err != nil {
					continue
				}
				lines := make([]string, 0)
				for _, line := range strings.Split(string(data), "\n") {
					line = strings.TrimSpace(line)
					if line != "" && !strings.HasPrefix(line, "#") {
						lines = append(lines, line)
					}
				}
				if len(lines) > 0 {
					return candidate, lines, true
				}
			}
		}
	}
	return "", nil, false
}

func isWatchOrderPoolFile(lf *LocalFile) bool {
	if lf == nil || lf.MediaId == 0 || lf.Metadata == nil {
		return false
	}
	// Main and special files can appear in a custom order; NC files cannot.
	return lf.Metadata.Type == LocalFileTypeMain || lf.Metadata.Type == LocalFileTypeSpecial
}

// WatchOrderPoolFiles returns the pooled local files for a watch order rooted
// at rootDir. When files sit directly in rootDir only those are pooled (so
// spin-off folders below it stay out); otherwise files in subfolders are used.
func WatchOrderPoolFiles(lfs []*LocalFile, rootDir string) []*LocalFile {
	rootDir = filepath.Clean(rootDir)
	hasDirect := false
	for _, lf := range lfs {
		if !isWatchOrderPoolFile(lf) {
			continue
		}
		if filepath.Clean(filepath.Dir(lf.GetPath())) == rootDir {
			hasDirect = true
			break
		}
	}

	pool := make([]*LocalFile, 0)
	for _, lf := range lfs {
		if !isWatchOrderPoolFile(lf) {
			continue
		}
		dir := filepath.Clean(filepath.Dir(lf.GetPath()))
		if hasDirect {
			if dir == rootDir {
				pool = append(pool, lf)
			}
			continue
		}
		if dir == rootDir || strings.HasPrefix(dir, rootDir+string(filepath.Separator)) {
			pool = append(pool, lf)
		}
	}
	return pool
}

// CandidateTitlesFromEntry maps local file paths to episode titles from an entry.
func CandidateTitlesFromEntry(e *Entry) map[string][]string {
	titlesByPath := make(map[string][]string)
	if e == nil {
		return titlesByPath
	}
	for _, ep := range e.Episodes {
		if ep.LocalFile == nil {
			continue
		}
		titles := make([]string, 0, 2)
		if ep.EpisodeTitle != "" {
			titles = append(titles, ep.EpisodeTitle)
		}
		if ep.DisplayTitle != "" && ep.DisplayTitle != ep.EpisodeTitle {
			titles = append(titles, ep.DisplayTitle)
		}
		if len(titles) > 0 {
			titlesByPath[ep.LocalFile.GetPath()] = titles
		}
	}
	return titlesByPath
}

var (
	leadingRangeRegex  = regexp.MustCompile(`^\s*(\d+)\s*[–—-]\s*(\d+)\s+`)
	leadingNumberRegex = regexp.MustCompile(`^\s*\d+\s*[-–—.)\]:]*\s+`)
	trailingRomanRegex = regexp.MustCompile(`([IVXivx]{1,6})\s*[–—-]\s*([IVXivx]{1,6})\s*$`)
)

type watchOrderLine struct {
	text   string
	number int // Leading line number, 0 when absent
}

// ResolveWatchOrder matches each watch order line to the best unused candidate
// by normalized title/filename similarity. Bare-numbered filenames also match
// by the line's leading number (users who pre-number files in custom order).
// Unmatched lines are skipped.
func ResolveWatchOrder(lines []string, candidates []*WatchOrderCandidate) []*WatchOrderEpisode {
	forms := make([][]string, len(candidates))
	for i, c := range candidates {
		forms[i] = watchOrderCandidateForms(c)
	}

	used := make([]bool, len(candidates))
	resolved := make([]*WatchOrderEpisode, 0, len(lines))
	for _, wl := range expandWatchOrderLines(lines) {
		title := watchOrderLineTitle(wl.text)
		if title == "" {
			continue
		}
		lineTokens := watchOrderTokens(title)
		if len(lineTokens) == 0 {
			continue
		}
		normalizedTitle := strings.Join(lineTokens, " ")

		bestIdx, bestScore := -1, 0.0
		for i, c := range candidates {
			if used[i] || c.LocalFile == nil {
				continue
			}
			score := 0.0
			for _, form := range forms[i] {
				s := watchOrderSimilarity(lineTokens, normalizedTitle, form)
				if s > score {
					score = s
				}
			}
			if wl.number > 0 && watchOrderBareFileNumber(c.LocalFile) == wl.number && score < 90 {
				score = 90
			}
			if score > bestScore {
				bestIdx, bestScore = i, score
			}
		}
		if bestIdx < 0 || bestScore < 70 {
			continue
		}
		used[bestIdx] = true
		c := candidates[bestIdx]
		lf := c.LocalFile
		// Display the user's own line title; metadata titles can be wrong for
		// specials whose files were numbered out of broadcast order.
		title = watchOrderLineTitle(wl.text)
		resolved = append(resolved, &WatchOrderEpisode{
			MediaId:        lf.MediaId,
			EpisodeNumber:  lf.GetEpisodeNumber(),
			ProgressNumber: lf.GetEpisodeNumber(),
			Title:          title,
			MediaTitle:     c.MediaTitle,
			MediaYear:      c.MediaYear,
			Path:           lf.GetPath(),
			CoverImage:     c.CoverImage,
			BannerImage:    c.BannerImage,
			EpisodeImage:   c.EpisodeImage,
			EpisodeSummary: c.EpisodeSummary,
		})
	}
	return resolved
}

var singleLeadingNumberRegex = regexp.MustCompile(`^\s*(\d+)\s*[-–—.)\]:]?\s+`)

func expandWatchOrderLines(lines []string) []watchOrderLine {
	expanded := make([]watchOrderLine, 0, len(lines))
	for _, line := range lines {
		expanded = append(expanded, expandWatchOrderLine(line)...)
	}
	return expanded
}

// expandWatchOrderLine expands a trailing roman numeral range like "Title I–VI"
// (optionally preceded by a matching "1–6" range) into one line per numeral.
func expandWatchOrderLine(line string) []watchOrderLine {
	number := 0
	if m := singleLeadingNumberRegex.FindStringSubmatch(line); m != nil && leadingRangeRegex.FindStringSubmatch(line) == nil {
		number, _ = strconv.Atoi(m[1])
	}

	m := trailingRomanRegex.FindStringSubmatch(line)
	if m == nil {
		return []watchOrderLine{{text: line, number: number}}
	}
	start, err1 := romanToInt(m[1])
	end, err2 := romanToInt(m[2])
	if err1 != nil || err2 != nil || end < start || end-start > 24 {
		return []watchOrderLine{{text: line, number: number}}
	}
	rangeFrom := 0
	if rm := leadingRangeRegex.FindStringSubmatch(line); rm != nil {
		from, _ := strconv.Atoi(rm[1])
		to, _ := strconv.Atoi(rm[2])
		if to-from != end-start {
			return []watchOrderLine{{text: line, number: 0}}
		}
		rangeFrom = from
	}
	prefix := line[:len(line)-len(m[0])]
	expanded := make([]watchOrderLine, 0, end-start+1)
	for i, n := 0, start; n <= end; n, i = n+1, i+1 {
		num := 0
		if rangeFrom > 0 {
			num = rangeFrom + i
		}
		expanded = append(expanded, watchOrderLine{text: prefix + watchOrderIntToRoman(n), number: num})
	}
	return expanded
}

// watchOrderBareFileNumber returns the file number when the filename stem is
// purely numeric (e.g. "12.mkv"), otherwise 0.
func watchOrderBareFileNumber(lf *LocalFile) int {
	if lf == nil {
		return 0
	}
	name := lf.Name
	if name == "" {
		name = filepath.Base(lf.GetPath())
	}
	stem := strings.TrimSpace(strings.TrimSuffix(name, filepath.Ext(name)))
	for _, r := range stem {
		if !unicode.IsDigit(r) {
			return 0
		}
	}
	n, err := strconv.Atoi(stem)
	if err != nil {
		return 0
	}
	return n
}

func watchOrderLineTitle(line string) string {
	if m := leadingRangeRegex.FindStringSubmatch(line); m != nil {
		return strings.TrimSpace(line[len(m[0]):])
	}
	if m := leadingNumberRegex.FindStringSubmatch(line); m != nil {
		return strings.TrimSpace(line[len(m[0]):])
	}
	return strings.TrimSpace(line)
}

func watchOrderCandidateForms(c *WatchOrderCandidate) []string {
	forms := make([]string, 0, 4)
	add := func(s string) {
		if n := watchOrderNormalize(s); n != "" {
			forms = append(forms, n)
		}
	}
	for _, t := range c.Titles {
		add(t)
	}
	if c.LocalFile == nil {
		return forms
	}
	add(c.LocalFile.GetParsedEpisodeTitle())
	name := c.LocalFile.Name
	if name == "" {
		name = filepath.Base(c.LocalFile.GetPath())
	}
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	add(stem)
	add(regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)`).ReplaceAllString(stem, " "))
	return forms
}

func watchOrderSimilarity(lineTokens []string, lineTitle, form string) float64 {
	if form == lineTitle {
		return 100
	}
	formTokens := strings.Fields(form)
	if len(formTokens) == 0 || len(lineTokens) == 0 {
		return 0
	}
	set := make(map[string]bool, len(lineTokens))
	for _, t := range lineTokens {
		set[t] = true
	}
	common := 0
	for _, t := range formTokens {
		if set[t] {
			common++
		}
	}
	if common == 0 {
		return 0
	}
	// F1 over token sets: penalizes both missing and extra tokens, so titles
	// sharing only the show name (e.g. different arcs) stay below threshold.
	return float64(2*common) / float64(len(lineTokens)+len(formTokens)) * 100
}

func watchOrderNormalize(s string) string {
	return strings.Join(watchOrderTokens(s), " ")
}

func watchOrderTokens(s string) []string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}
	romanTokens := map[string]string{
		"i": "1", "ii": "2", "iii": "3", "iv": "4", "v": "5", "vi": "6",
		"vii": "7", "viii": "8", "ix": "9", "x": "10", "xi": "11", "xii": "12",
		"xiii": "13", "xiv": "14", "xv": "15", "xvi": "16", "xvii": "17", "xviii": "18",
		"xix": "19", "xx": "20",
	}
	tokens := make([]string, 0)
	for _, t := range strings.Fields(b.String()) {
		if t == "the" || t == "part" {
			continue
		}
		if n, ok := romanTokens[t]; ok {
			t = n
		}
		tokens = append(tokens, t)
	}
	return tokens
}

func romanToInt(s string) (int, error) {
	values := map[byte]int{'i': 1, 'v': 5, 'x': 10, 'l': 50, 'c': 100}
	s = strings.ToLower(s)
	total, prev := 0, 0
	for i := len(s) - 1; i >= 0; i-- {
		v, ok := values[s[i]]
		if !ok {
			return 0, strconv.ErrSyntax
		}
		if v < prev {
			total -= v
		} else {
			total += v
			prev = v
		}
	}
	return total, nil
}

func watchOrderIntToRoman(n int) string {
	if n <= 0 {
		return ""
	}
	table := []struct {
		value  int
		symbol string
	}{{10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}}
	var b strings.Builder
	for _, row := range table {
		for n >= row.value {
			b.WriteString(row.symbol)
			n -= row.value
		}
	}
	return b.String()
}
