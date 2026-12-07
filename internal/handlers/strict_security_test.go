package handlers

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsStrictFsPathAllowedRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "link")

	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks not supported: %v", err)
	}

	require.False(t, isStrictFsPathAllowed(filepath.Join(link, "secret.mkv"), []string{root}))
	require.True(t, isStrictFsPathAllowed(filepath.Join(root, "new", "episode.mkv"), []string{root}))
}

func TestIsStrictFsPathAllowedResolvesSymlinkedRoot(t *testing.T) {
	root := t.TempDir()
	parent := t.TempDir()
	link := filepath.Join(parent, "library")

	if err := os.Symlink(root, link); err != nil {
		t.Skipf("symlinks not supported: %v", err)
	}

	require.True(t, isStrictFsPathAllowed(filepath.Join(root, "episode.mkv"), []string{link}))
}
