package directstream

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReadStrmURL(t *testing.T) {
	dir := t.TempDir()

	t.Run("reads first URL and skips comments", func(t *testing.T) {
		path := filepath.Join(dir, "a.strm")
		require.NoError(t, os.WriteFile(path, []byte("# comment\n\nhttps://example.com/video.mkv\nhttps://ignored.example\n"), 0o644))

		got, err := readStrmURL(path)
		require.NoError(t, err)
		require.Equal(t, "https://example.com/video.mkv", got)
	})

	t.Run("rejects non-http URL", func(t *testing.T) {
		path := filepath.Join(dir, "b.strm")
		require.NoError(t, os.WriteFile(path, []byte("/local/video.mkv\n"), 0o644))

		_, err := readStrmURL(path)
		require.Error(t, err)
	})

	t.Run("rejects empty file", func(t *testing.T) {
		path := filepath.Join(dir, "c.strm")
		require.NoError(t, os.WriteFile(path, []byte("# nothing\n"), 0o644))

		_, err := readStrmURL(path)
		require.Error(t, err)
	})
}
