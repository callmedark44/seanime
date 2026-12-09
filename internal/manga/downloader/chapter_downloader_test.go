package chapter_downloader

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPackChapterCBZPreservesRegistryOrder(t *testing.T) {
	downloadDir := t.TempDir()
	chapterDir := "weebcentral_1_chapter_1"
	require.NoError(t, os.MkdirAll(filepath.Join(downloadDir, chapterDir), 0o755))

	// Panels exist on disk in an order unrelated to the registry index.
	for _, name := range []string{"10.jxl", "02.jxl", "01.jxl"} {
		require.NoError(t, os.WriteFile(filepath.Join(downloadDir, chapterDir, name), []byte(name), 0o644))
	}

	registry := Registry{
		0: {Index: 0, Filename: "01.jxl"},
		1: {Index: 1, Filename: "02.jxl"},
		2: {Index: 2, Filename: "10.jxl"},
	}

	root, err := os.OpenRoot(downloadDir)
	require.NoError(t, err)
	defer root.Close()

	queueInfo := &QueueInfo{
		DownloadID: DownloadID{Provider: "weebcentral", MediaId: 1, ChapterId: "chapter", ChapterNumber: "1"},
		MangaTitle: "Test Manga",
	}

	relPath, err := packChapterCBZ(root, chapterDir, queueInfo, registry)
	require.NoError(t, err)
	require.Equal(t, filepath.Join("Test Manga", "1.cbz"), relPath)

	zr, err := zip.OpenReader(filepath.Join(downloadDir, relPath))
	require.NoError(t, err)
	defer zr.Close()

	names := make([]string, 0, len(zr.File))
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	require.Equal(t, []string{ChapterArchiveManifestFile, ChapterArchiveRegistryFile, "01.jxl", "02.jxl", "10.jxl"}, names)

	manifest, err := readChapterArchiveManifest(filepath.Join(downloadDir, relPath))
	require.NoError(t, err)
	require.Equal(t, "chapter", manifest.ChapterId)
	require.Equal(t, "Test Manga", manifest.Title)
}

func TestPackChapterCBZDoesNotClobberOtherChapter(t *testing.T) {
	downloadDir := t.TempDir()
	chapterDir := "weebcentral_1_chapter_1"
	require.NoError(t, os.MkdirAll(filepath.Join(downloadDir, chapterDir), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(downloadDir, chapterDir, "01.jxl"), []byte("panel"), 0o644))

	root, err := os.OpenRoot(downloadDir)
	require.NoError(t, err)
	defer root.Close()

	registry := Registry{0: {Index: 0, Filename: "01.jxl"}}

	first := &QueueInfo{
		DownloadID: DownloadID{Provider: "weebcentral", MediaId: 1, ChapterId: "chapter-a", ChapterNumber: "1"},
		MangaTitle: "Test Manga",
	}
	relPath, err := packChapterCBZ(root, chapterDir, first, registry)
	require.NoError(t, err)

	second := &QueueInfo{
		DownloadID: DownloadID{Provider: "weebcentral", MediaId: 1, ChapterId: "chapter-b", ChapterNumber: "1"},
		MangaTitle: "Test Manga",
	}
	relPath2, err := packChapterCBZ(root, chapterDir, second, registry)
	require.NoError(t, err)

	require.NotEqual(t, relPath, relPath2)
	manifest, err := readChapterArchiveManifest(filepath.Join(downloadDir, relPath))
	require.NoError(t, err)
	require.Equal(t, "chapter-a", manifest.ChapterId)
}
