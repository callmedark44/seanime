// migrate_manga_downloads repacks legacy loose manga chapter folders into
// "<Manga Title>/<chapter>.cbz" archives.
//
//	go run ./codegen/migrate_manga_downloads -dir ~/.config/Seanime/manga \
//	  -collection ~/.config/Seanime/cache/anilist/manga-collection.cache
//
// Each archive is verified (every registry entry present with the same size)
// before the original folder is deleted. Use -dry-run to only report.
package main

import (
	"archive/zip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	chapter_downloader "seanime/internal/manga/downloader"
)

func main() {
	var (
		dir        = flag.String("dir", "", "manga download directory")
		collection = flag.String("collection", "", "path to the AniList manga collection cache (for titles)")
		title      = flag.String("title", "", "title override for all chapters")
		dryRun     = flag.Bool("dry-run", false, "report without writing or deleting")
	)
	flag.Parse()

	if *dir == "" {
		fail("-dir is required")
	}

	titles := map[int]string{}
	if *collection != "" {
		var err error
		titles, err = loadTitles(*collection)
		if err != nil {
			fail(err.Error())
		}
	}

	entries, err := os.ReadDir(*dir)
	if err != nil {
		fail(err.Error())
	}

	migrated, skipped := 0, 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		id, ok := chapter_downloader.ParseChapterDirName(entry.Name())
		if !ok {
			continue
		}

		chapterDir := filepath.Join(*dir, entry.Name())
		registry, err := readRegistry(filepath.Join(chapterDir, "registry.json"))
		if err != nil {
			fmt.Printf("SKIP %s: %v\n", entry.Name(), err)
			skipped++
			continue
		}
		if len(registry) == 0 {
			fmt.Printf("SKIP %s: empty registry\n", entry.Name())
			skipped++
			continue
		}

		mangaTitle := *title
		if mangaTitle == "" {
			mangaTitle = titles[id.MediaId]
		}
		if mangaTitle == "" {
			mangaTitle = fmt.Sprintf("manga-%d", id.MediaId)
		}

		target, err := packChapter(*dir, chapterDir, id, mangaTitle, registry, *dryRun)
		if err != nil {
			fmt.Printf("SKIP %s: %v\n", entry.Name(), err)
			skipped++
			continue
		}

		if *dryRun {
			fmt.Printf("WOULD MIGRATE %s -> %s\n", entry.Name(), target)
		} else {
			if err := os.RemoveAll(chapterDir); err != nil {
				fmt.Printf("MIGRATED %s -> %s (failed to delete original: %v)\n", entry.Name(), target, err)
			} else {
				fmt.Printf("MIGRATED %s -> %s\n", entry.Name(), target)
			}
		}
		migrated++
	}

	fmt.Printf("done: %d migrated, %d skipped\n", migrated, skipped)
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "migrate_manga_downloads:", msg)
	os.Exit(1)
}

// packChapter writes and verifies the archive. It returns the archive path
// relative to downloadDir.
func packChapter(downloadDir, chapterDir string, id chapter_downloader.DownloadID, mangaTitle string, registry chapter_downloader.Registry, dryRun bool) (string, error) {
	title := chapter_downloader.SanitizeChapterFolderName(mangaTitle)
	if title == "" {
		title = fmt.Sprintf("manga-%d", id.MediaId)
	}
	fileName := chapter_downloader.SanitizeChapterFolderName(id.ChapterNumber)
	if fileName == "" {
		fileName = "chapter-" + chapter_downloader.SanitizeChapterFolderName(id.ChapterId)
	}
	if fileName == "" {
		fileName = "chapter"
	}

	titleDir := filepath.Join(downloadDir, title)
	rel := filepath.Join(title, fileName+chapter_downloader.ChapterArchiveExtension)
	for i := 2; ; i++ {
		existing, err := readManifest(filepath.Join(downloadDir, rel))
		if err != nil {
			break
		}
		if existing.Provider == id.Provider && existing.MediaId == id.MediaId && existing.ChapterId == id.ChapterId {
			break
		}
		rel = filepath.Join(title, fmt.Sprintf("%s-%d%s", fileName, i, chapter_downloader.ChapterArchiveExtension))
	}
	target := filepath.Join(downloadDir, rel)

	if dryRun {
		return rel, nil
	}

	if err := os.MkdirAll(titleDir, os.ModePerm); err != nil {
		return "", err
	}

	tmp, err := os.CreateTemp(titleDir, ".migrate-*.cbz")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	zw := zip.NewWriter(tmp)

	manifestJSON, _ := json.Marshal(chapter_downloader.ChapterArchiveManifest{DownloadID: id, Title: mangaTitle})
	w, err := zw.Create(chapter_downloader.ChapterArchiveManifestFile)
	if err != nil {
		tmp.Close()
		return "", err
	}
	if _, err := w.Write(manifestJSON); err != nil {
		tmp.Close()
		return "", err
	}

	registryJSON, _ := json.Marshal(registry)
	w, err = zw.Create(chapter_downloader.ChapterArchiveRegistryFile)
	if err != nil {
		tmp.Close()
		return "", err
	}
	if _, err := w.Write(registryJSON); err != nil {
		tmp.Close()
		return "", err
	}

	indexes := make([]int, 0, len(registry))
	for index := range registry {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)

	for _, index := range indexes {
		info := registry[index]
		panel, err := os.Open(filepath.Join(chapterDir, info.Filename))
		if err != nil {
			tmp.Close()
			return "", err
		}
		w, err := zw.Create(info.Filename)
		if err == nil {
			_, err = io.Copy(w, panel)
		}
		panel.Close()
		if err != nil {
			tmp.Close()
			return "", err
		}
	}

	if err := zw.Close(); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}

	if err := verifyArchive(tmpPath, registry); err != nil {
		return "", err
	}

	if err := os.Rename(tmpPath, target); err != nil {
		return "", err
	}

	return rel, nil
}

// verifyArchive checks that every registry entry exists with the expected size.
func verifyArchive(archivePath string, registry chapter_downloader.Registry) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer zr.Close()

	sizes := make(map[string]uint64)
	for _, f := range zr.File {
		sizes[f.Name] = f.UncompressedSize64
	}
	if _, ok := sizes[chapter_downloader.ChapterArchiveManifestFile]; !ok {
		return fmt.Errorf("manifest missing from archive")
	}
	if _, ok := sizes[chapter_downloader.ChapterArchiveRegistryFile]; !ok {
		return fmt.Errorf("registry missing from archive")
	}
	for _, info := range registry {
		size, ok := sizes[info.Filename]
		if !ok {
			return fmt.Errorf("panel %s missing from archive", info.Filename)
		}
		if int64(size) != info.Size {
			return fmt.Errorf("panel %s size mismatch: archive %d, registry %d", info.Filename, size, info.Size)
		}
	}
	return nil
}

func readRegistry(path string) (chapter_downloader.Registry, error) {
	var registry chapter_downloader.Registry
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &registry); err != nil {
		return nil, err
	}
	return registry, nil
}

func readManifest(archivePath string) (chapter_downloader.ChapterArchiveManifest, error) {
	var manifest chapter_downloader.ChapterArchiveManifest
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return manifest, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != chapter_downloader.ChapterArchiveManifestFile {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return manifest, err
		}
		defer rc.Close()
		return manifest, json.NewDecoder(rc).Decode(&manifest)
	}
	return manifest, fmt.Errorf("manifest not found")
}

// loadTitles extracts mediaId -> title from the cached AniList manga collection.
func loadTitles(path string) (map[int]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var root map[string]struct {
		Value struct {
			MediaListCollection struct {
				Lists []struct {
					Entries []struct {
						Media struct {
							ID    int `json:"id"`
							Title struct {
								Native        string `json:"native"`
								Romaji        string `json:"romaji"`
								English       string `json:"english"`
								UserPreferred string `json:"userPreferred"`
							} `json:"title"`
						} `json:"media"`
					} `json:"entries"`
				} `json:"lists"`
			} `json:"MediaListCollection"`
		} `json:"value"`
	}

	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}

	titles := make(map[int]string)
	for _, bucket := range root {
		for _, list := range bucket.Value.MediaListCollection.Lists {
			for _, entry := range list.Entries {
				media := entry.Media
				title := media.Title.UserPreferred
				if title == "" {
					title = media.Title.Romaji
				}
				if title == "" {
					title = media.Title.English
				}
				if title == "" {
					title = media.Title.Native
				}
				if media.ID != 0 && title != "" {
					titles[media.ID] = strings.TrimSpace(title)
				}
			}
		}
	}

	return titles, nil
}
