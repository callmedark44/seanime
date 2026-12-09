package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenMangaDownloadFileRejectsEscapes(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "series"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "series", "01.jxl"), []byte("jxl"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(dir), "outside.jxl")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside) })

	f, err := OpenMangaDownloadFile(dir, "/series/01.jxl")
	if err != nil {
		t.Fatalf("expected file to open: %v", err)
	}
	f.Close()

	for _, p := range []string{"/../outside.jxl", "/%2e%2e/outside.jxl", "/series"} {
		if _, err := OpenMangaDownloadFile(dir, p); err == nil {
			t.Errorf("expected %q to be rejected", p)
		}
	}
}
