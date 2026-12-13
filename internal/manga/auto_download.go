package manga

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	hibikemanga "seanime/internal/extension/hibike/manga"
	"seanime/internal/notifier"
	"seanime/internal/util"
)

const (
	defaultMangaAutoDownloadInterval = 30 * time.Minute
	mangaAutoDownloadInitialDelay    = 30 * time.Second
	maxMangaAutoDownloadPerRun       = 10
)

func (d *Downloader) autoDownloadLoop() {
	timer := time.NewTimer(mangaAutoDownloadInitialDelay)
	defer timer.Stop()

	for {
		select {
		case <-timer.C:
			_ = d.RunAutoDownloadOnce()
			interval := defaultMangaAutoDownloadInterval
			if settings := d.getMangaSettings(); settings != nil && settings.AutoDownloadInterval > 0 {
				interval = time.Duration(settings.AutoDownloadInterval) * time.Minute
			}
			timer.Reset(interval)
		case <-d.autoDownloadCh:
			return
		}
	}
}

// RunAutoDownloadOnce checks monitored manga for newly released chapters and enqueues them.
// The baseline starts at the latest chapter when a manga is first checked, then advances as the
// user reads or downloads chapters. Chapters between the baseline and the latest release are
// considered backlog, not new releases, and are not downloaded.
func (d *Downloader) RunAutoDownloadOnce() (err error) {
	defer util.HandlePanicInModuleWithError("manga/RunAutoDownloadOnce", &err)

	settings := d.getMangaSettings()
	if settings == nil || !settings.AutoDownloadEnabled || d.isOfflineRef.Get() {
		return nil
	}
	if d.getMangaCollection == nil {
		return nil
	}

	collection, err := d.getMangaCollection()
	if err != nil || collection == nil {
		return err
	}

	entries, err := d.database.GetMangaAutoDownloadEntries()
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}

	preferences, _ := d.repository.GetMangaPreferences()

	for _, entry := range entries {
		listEntry, found := collection.GetListEntryFromMangaId(entry.MediaID)
		if !found || listEntry.GetMedia() == nil {
			continue
		}

		// Each manga can use its own source. Fall back to the server-wide default.
		provider := ""
		if preferences != nil {
			provider = preferences.Entries[entry.MediaID].Provider
		}
		if provider == "" {
			provider = d.repository.defaultMangaProvider()
		}
		if provider == "" {
			continue
		}

		container, err := d.repository.GetMangaChapterContainer(&GetMangaChapterContainerOptions{
			Provider: provider,
			MediaId:  entry.MediaID,
			Titles:   listEntry.GetMedia().GetAllTitles(),
			Year:     listEntry.GetMedia().GetStartYearSafe(),
		})
		if err != nil || container == nil {
			continue
		}

		data, _ := d.GetMediaDownloads(entry.MediaID, true)
		existing := getExistingChapterNumbers(data)
		if progress := listEntry.GetProgress(); progress != nil {
			existing = append(existing, float64(*progress))
		}
		userMax := maxChapterNumber(existing)
		latest := latestChapterNumber(container.Chapters)

		// Establish or advance the baseline without downloading a large backlog.
		if !entry.BaselineSet || userMax > entry.BaselineChapter {
			baseline := entry.BaselineChapter
			if userMax > baseline {
				baseline = userMax
			}
			// A small tail (within one run's limit) is downloaded rather than skipped;
			// only a large gap is treated as backlog and folded into the baseline.
			if latest-baseline > float64(maxMangaAutoDownloadPerRun) {
				baseline = latest
			}
			_ = d.database.UpdateMangaAutoDownloadBaseline(entry.MediaID, baseline)
			continue
		}

		chapters := selectChaptersToAutoDownload(container.Chapters, entry.BaselineChapter)
		highestQueued := entry.BaselineChapter
		queuedNumbers := make([]string, 0, len(chapters))
		for _, chapter := range chapters {
			err := d.DownloadChapter(DownloadChapterOptions{
				Provider:  provider,
				MediaId:   entry.MediaID,
				ChapterId: chapter.ID,
				Title:     listEntry.GetMedia().GetPreferredTitle(),
			})
			if err != nil {
				break
			}
			queuedNumbers = append(queuedNumbers, chapter.Chapter)
			if number, err := strconv.ParseFloat(chapter.Chapter, 64); err == nil && number > highestQueued {
				highestQueued = number
			}
			time.Sleep(400 * time.Millisecond)
		}
		if highestQueued > entry.BaselineChapter {
			_ = d.database.UpdateMangaAutoDownloadBaseline(entry.MediaID, highestQueued)
			d.chapterDownloader.EnsureRunning()
		}
		if len(queuedNumbers) > 0 {
			notifier.GlobalNotifier.Notify(
				notifier.AutoDownloader,
				fmt.Sprintf("%d new %s for %s added to the download queue (%s).",
					len(queuedNumbers),
					util.Pluralize(len(queuedNumbers), "chapter", "chapters"),
					listEntry.GetMedia().GetPreferredTitle(),
					strings.Join(queuedNumbers, ", "),
				),
			)
		}
	}

	return nil
}

func getExistingChapterNumbers(data MediaDownloadData) []float64 {
	numbers := make([]float64, 0)
	appendFrom := func(m ProviderDownloadMap) {
		for _, chapters := range m {
			for _, chapter := range chapters {
				if number, err := strconv.ParseFloat(chapter.ChapterNumber, 64); err == nil {
					numbers = append(numbers, number)
				}
			}
		}
	}
	appendFrom(data.Downloaded)
	appendFrom(data.Queued)
	return numbers
}

func maxChapterNumber(numbers []float64) float64 {
	max := 0.0
	for _, number := range numbers {
		if number > max {
			max = number
		}
	}
	return max
}

func latestChapterNumber(chapters []*hibikemanga.ChapterDetails) float64 {
	max := 0.0
	for _, chapter := range chapters {
		if chapter == nil {
			continue
		}
		if number, err := strconv.ParseFloat(chapter.Chapter, 64); err == nil && number > max {
			max = number
		}
	}
	return max
}

// selectChaptersToAutoDownload returns at most maxMangaAutoDownloadPerRun chapters newer than baseline.
func selectChaptersToAutoDownload(chapters []*hibikemanga.ChapterDetails, baseline float64) []*hibikemanga.ChapterDetails {
	type numberedChapter struct {
		number  float64
		chapter *hibikemanga.ChapterDetails
	}

	numbered := make([]numberedChapter, 0, len(chapters))
	seen := make(map[float64]struct{})
	for _, chapter := range chapters {
		if chapter == nil {
			continue
		}
		number, err := strconv.ParseFloat(chapter.Chapter, 64)
		if err != nil {
			continue
		}
		if _, ok := seen[number]; ok {
			continue
		}
		seen[number] = struct{}{}
		numbered = append(numbered, numberedChapter{number: number, chapter: chapter})
	}
	sort.Slice(numbered, func(i, j int) bool { return numbered[i].number < numbered[j].number })

	ret := make([]*hibikemanga.ChapterDetails, 0)
	for _, item := range numbered {
		if item.number <= baseline {
			continue
		}
		ret = append(ret, item.chapter)
		if len(ret) >= maxMangaAutoDownloadPerRun {
			break
		}
	}
	return ret
}
