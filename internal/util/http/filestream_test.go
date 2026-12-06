package httputil

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
)

func TestCleanupFileStreamCache(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)

	dir := GetFileStreamCacheDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, "filestream_stale.tmp")
	if err := os.WriteFile(stale, []byte("stale"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := CleanupFileStreamCache(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("expected stale cache file to be removed, got %v", err)
	}
}

func TestNewFileStreamUsesCacheDirAndCleansUp(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)

	logger := zerolog.Nop()
	stream, err := NewFileStream(context.Background(), &logger, 4)
	if err != nil {
		t.Fatal(err)
	}

	name := stream.file.Name()
	if filepath.Dir(name) != GetFileStreamCacheDir() {
		t.Fatalf("expected file in cache dir, got %s", name)
	}

	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatalf("expected cache file to be removed on close, got %v", err)
	}
}
