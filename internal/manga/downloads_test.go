package manga

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"seanime/internal/util"
	"testing"

	chapter_downloader "seanime/internal/manga/downloader"

	"github.com/goccy/go-json"
	"github.com/stretchr/testify/require"
)

func writeChapterArchive(t *testing.T, downloadDir string, relPath string, id chapter_downloader.DownloadID, panels map[int]string) {
	t.Helper()

	archivePath := filepath.Join(downloadDir, filepath.FromSlash(relPath))
	require.NoError(t, os.MkdirAll(filepath.Dir(archivePath), 0o755))

	f, err := os.Create(archivePath)
	require.NoError(t, err)
	zw := zip.NewWriter(f)

	manifest, err := json.Marshal(chapter_downloader.ChapterArchiveManifest{DownloadID: id, Title: "Test Manga"})
	require.NoError(t, err)
	w, err := zw.Create(chapter_downloader.ChapterArchiveManifestFile)
	require.NoError(t, err)
	_, err = w.Write(manifest)
	require.NoError(t, err)

	registry := make(chapter_downloader.Registry)
	for index, filename := range panels {
		registry[index] = chapter_downloader.PageInfo{Index: index, Filename: filename, Size: int64(len("panel") + index)}
	}
	registryJSON, err := json.Marshal(registry)
	require.NoError(t, err)
	w, err = zw.Create(chapter_downloader.ChapterArchiveRegistryFile)
	require.NoError(t, err)
	_, err = w.Write(registryJSON)
	require.NoError(t, err)

	for index, filename := range panels {
		w, err := zw.Create(filename)
		require.NoError(t, err)
		_, err = w.Write([]byte("panel" + string(rune('A'+index))))
		require.NoError(t, err)
	}

	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())
}

func TestGetDownloadedMangaPageReaderFromArchive(t *testing.T) {
	downloadDir := t.TempDir()
	id := chapter_downloader.DownloadID{Provider: "weebcentral", MediaId: 1, ChapterId: "chapter-1", ChapterNumber: "1"}
	// Registry indices are deliberately out of filename order.
	writeChapterArchive(t, downloadDir, "Test Manga/1.cbz", id, map[int]string{0: "02.jxl", 1: "01.jxl", 2: "03.jxl"})

	r := &Repository{logger: util.NewLogger(), downloadDir: downloadDir}

	reader, relPath, err := r.GetDownloadedMangaPageReader("weebcentral", 1, "chapter-1", 0)
	require.NoError(t, err)
	data, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.NoError(t, reader.Close())

	require.Equal(t, "Test Manga/1.cbz/02.jxl", relPath)
	require.Equal(t, "panelA", string(data))

	_, relPath, err = r.GetDownloadedMangaPageReader("weebcentral", 1, "chapter-1", 2)
	require.NoError(t, err)
	require.Equal(t, "Test Manga/1.cbz/03.jxl", relPath)

	_, _, err = r.GetDownloadedMangaPageReader("weebcentral", 1, "chapter-1", 3)
	require.ErrorIs(t, err, ErrChapterNotDownloaded)

	_, _, err = r.GetDownloadedMangaPageReader("weebcentral", 2, "chapter-1", 0)
	require.ErrorIs(t, err, ErrChapterNotDownloaded)
}

func TestSplitArchivePagePath(t *testing.T) {
	archiveRel, entry, ok := splitArchivePagePath("Manga Title/1.cbz/01.jxl")
	require.True(t, ok)
	require.Equal(t, "Manga Title/1.cbz", archiveRel)
	require.Equal(t, "01.jxl", entry)

	_, _, ok = splitArchivePagePath("weebcentral_1_x_1/01.jpg")
	require.False(t, ok)
}
