package scanner

import (
	"os"
	"path/filepath"
	"seanime/internal/events"
	"seanime/internal/util"
	"testing"
	"time"
)

func TestWatcher_RenameTriggersRescanWithoutNotification(t *testing.T) {
	libraryDir := t.TempDir()
	trashDir := t.TempDir()
	filePath := filepath.Join(libraryDir, "episode.mkv")
	if err := os.WriteFile(filePath, []byte("video"), 0644); err != nil {
		t.Fatal(err)
	}

	watcher, wsEventManager := newTestWatcher(t, libraryDir)
	fileActionCh := watchForFileActions(watcher)

	if err := os.Rename(filePath, filepath.Join(trashDir, "episode.mkv")); err != nil {
		t.Fatal(err)
	}

	waitForFileAction(t, fileActionCh)

	for _, event := range wsEventManager.Events() {
		if event.Type == events.LibraryWatcherFileRemoved {
			t.Fatal("did not expect a file-removed notification for a rename or trash move")
		}
	}
}

func TestWatcher_RemoveTriggersNotification(t *testing.T) {
	libraryDir := t.TempDir()
	filePath := filepath.Join(libraryDir, "episode.mkv")
	if err := os.WriteFile(filePath, []byte("video"), 0644); err != nil {
		t.Fatal(err)
	}

	watcher, wsEventManager := newTestWatcher(t, libraryDir)
	fileActionCh := watchForFileActions(watcher)

	if err := os.Remove(filePath); err != nil {
		t.Fatal(err)
	}

	waitForFileAction(t, fileActionCh)

	for _, event := range wsEventManager.Events() {
		if event.Type == events.LibraryWatcherFileRemoved {
			return
		}
	}

	t.Fatal("expected a library-watcher-file-removed event")
}

func newTestWatcher(t *testing.T, libraryDir string) (*Watcher, *events.MockWSEventManager) {
	t.Helper()

	wsEventManager := events.NewMockWSEventManager(util.NewLogger())
	watcher, err := NewWatcher(&NewWatcherOptions{
		Logger:         util.NewLogger(),
		WSEventManager: wsEventManager,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(watcher.StopWatching)

	if err := watcher.InitLibraryFileWatcher(&WatchLibraryFilesOptions{
		LibraryPaths: []string{libraryDir},
	}); err != nil {
		t.Fatal(err)
	}

	return watcher, wsEventManager
}

func watchForFileActions(watcher *Watcher) chan struct{} {
	fileActionCh := make(chan struct{}, 1)
	watcher.StartWatching(func() {
		select {
		case fileActionCh <- struct{}{}:
		default:
		}
	})
	time.Sleep(100 * time.Millisecond)
	return fileActionCh
}

func waitForFileAction(t *testing.T, fileActionCh chan struct{}) {
	t.Helper()
	select {
	case <-fileActionCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected a file action")
	}
}
