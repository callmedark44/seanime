package torrentstream

import (
	"sync"
	"testing"
)

func TestClientCurrentStreamAccessors(t *testing.T) {
	c := &Client{}

	if _, _, ok := c.getCurrentStream(); ok {
		t.Fatal("expected no current stream on a fresh client")
	}

	c.setCurrentStream(nil, nil)
	if _, _, ok := c.getCurrentStream(); !ok {
		t.Fatal("expected a current stream after setCurrentStream")
	}

	c.setTorrentStatus(TorrentStatus{ProgressPercentage: 42})
	if got := c.getTorrentStatus().ProgressPercentage; got != 42 {
		t.Fatalf("expected status 42, got %f", got)
	}

	c.clearCurrentStream()
	if _, _, ok := c.getCurrentStream(); ok {
		t.Fatal("expected no current stream after clearCurrentStream")
	}
	if got := c.getTorrentStatus(); got != (TorrentStatus{}) {
		t.Fatalf("expected cleared status, got %+v", got)
	}
}

// Run with -race: fails if the shared stream state is accessed without synchronization.
func TestClientCurrentStreamConcurrentAccess(t *testing.T) {
	c := &Client{}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				switch i % 4 {
				case 0:
					c.setCurrentStream(nil, nil)
				case 1:
					c.clearCurrentStream()
				case 2:
					_, _, _ = c.getCurrentStream()
					_, _ = c.getCurrentTorrent()
					_, _ = c.getCurrentFile()
				case 3:
					c.setTorrentStatus(TorrentStatus{ProgressPercentage: float64(j)})
					_ = c.getTorrentStatus()
				}
			}
		}(i)
	}
	wg.Wait()
}
