package httputil

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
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

func TestFileStreamWriteAndFlushWakesReadersAndCloseUnblocks(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fs, err := NewFileStream(ctx, nil, 32)
	require.NoError(t, err)
	defer fs.Close()

	reader, err := fs.NewReader()
	require.NoError(t, err)

	readErrCh := make(chan error, 1)
	readDataCh := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 5)
		_, rErr := io.ReadFull(reader, buf)
		if rErr != nil {
			readErrCh <- rErr
			return
		}
		readDataCh <- buf
	}()

	// Give the reader a moment to block on notifyCh before writing.
	time.Sleep(15 * time.Millisecond)

	var downstream bytes.Buffer
	require.NoError(t, fs.WriteAndFlush(bytes.NewReader([]byte("hello")), &downstream, 0))
	require.Equal(t, "hello", downstream.String())

	select {
	case data := <-readDataCh:
		require.Equal(t, "hello", string(data))
	case rErr := <-readErrCh:
		t.Fatalf("unexpected read error: %v", rErr)
	case <-time.After(time.Second):
		t.Fatal("expected reader to wake immediately after WriteAndFlush")
	}

	// Next read past cached bytes blocks until Close unblocks it immediately.
	blockedErrCh := make(chan error, 1)
	go func() {
		buf := make([]byte, 5)
		_, rErr := reader.Read(buf)
		blockedErrCh <- rErr
	}()

	time.Sleep(15 * time.Millisecond)
	require.NoError(t, reader.Close())

	select {
	case rErr := <-blockedErrCh:
		require.ErrorIs(t, rErr, io.ErrClosedPipe)
	case <-time.After(time.Second):
		t.Fatal("expected reader.Close to unblock Read immediately")
	}
}

func TestFileStreamWriteRangeAndPieceEnd(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fs, err := NewFileStream(ctx, nil, 100)
	require.NoError(t, err)
	defer fs.Close()

	require.NoError(t, fs.WriteRange(10, []byte("abcd")))
	require.NoError(t, fs.WriteRange(14, []byte("efgh")))

	require.True(t, fs.IsRangeAvailable(10, 17))
	require.False(t, fs.IsRangeAvailable(10, 18))

	end, ok := fs.PieceEnd(12)
	require.True(t, ok)
	require.Equal(t, int64(17), end)
}
