package chapter_downloader

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/goccy/go-json"
)

var ErrChapterArchiveManifestNotFound = errors.New("chapter archive manifest not found")

// ScanChapterArchives lists packed chapter archives under downloadDir.
func ScanChapterArchives(downloadDir string) []ChapterArchiveInfo {
	ret := make([]ChapterArchiveInfo, 0)
	entries, err := os.ReadDir(downloadDir)
	if err != nil {
		return ret
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		subEntries, err := os.ReadDir(filepath.Join(downloadDir, entry.Name()))
		if err != nil {
			continue
		}
		for _, sub := range subEntries {
			if sub.IsDir() || !strings.EqualFold(filepath.Ext(sub.Name()), ChapterArchiveExtension) {
				continue
			}
			relPath := filepath.Join(entry.Name(), sub.Name())
			manifest, err := readChapterArchiveManifest(filepath.Join(downloadDir, relPath))
			if err != nil {
				continue
			}
			ret = append(ret, ChapterArchiveInfo{RelPath: relPath, Manifest: manifest})
		}
	}
	return ret
}

// readChapterArchiveManifest reads download.json from an archive on disk.
func readChapterArchiveManifest(archivePath string) (ChapterArchiveManifest, error) {
	var manifest ChapterArchiveManifest
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return manifest, err
	}
	defer zr.Close()
	return findChapterArchiveManifest(zr.File)
}

// readChapterArchiveManifestFromRoot reads download.json through an os.Root.
func readChapterArchiveManifestFromRoot(root *os.Root, relPath string) (ChapterArchiveManifest, error) {
	var manifest ChapterArchiveManifest
	f, err := root.Open(relPath)
	if err != nil {
		return manifest, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return manifest, err
	}
	zr, err := zip.NewReader(f, stat.Size())
	if err != nil {
		return manifest, err
	}
	return findChapterArchiveManifest(zr.File)
}

func findChapterArchiveManifest(files []*zip.File) (ChapterArchiveManifest, error) {
	var manifest ChapterArchiveManifest
	for _, f := range files {
		if f.Name != ChapterArchiveManifestFile {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return manifest, err
		}
		defer rc.Close()
		if err := json.NewDecoder(rc).Decode(&manifest); err != nil {
			return manifest, err
		}
		return manifest, nil
	}
	return manifest, ErrChapterArchiveManifestNotFound
}
