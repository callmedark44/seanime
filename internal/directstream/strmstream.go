package directstream

import (
	"bufio"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"seanime/internal/mkvparser"
	"seanime/internal/player"
)

////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
// STRM File
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

var _ Stream = (*StrmStream)(nil)

// StrmStream proxies the URL contained in a local .strm file while keeping
// local-file playback semantics (continuity, watch history, external player matching).
type StrmStream struct {
	httpBaseStream
}

func (s *StrmStream) Type() player.PlaybackType {
	return player.PlaybackTypeLocalFile
}

func (s *StrmStream) LoadPlaybackInfo() (*player.PlaybackInfo, error) {
	return s.httpBaseStream.loadPlaybackInfo(s.Type())
}

func (s *StrmStream) GetStreamHandler() http.Handler {
	return s.httpBaseStream.getStreamHandler(s)
}

func (s *StrmStream) GetAttachmentByName(filename string) (*mkvparser.AttachmentInfo, bool) {
	return getAttachmentByName(s.manager.playbackCtx, s, filename)
}

// readStrmURL returns the first non-empty, non-comment line of a .strm file.
func readStrmURL(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("cannot open strm file: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		u, err := url.Parse(line)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "", fmt.Errorf("strm file does not contain a valid http(s) URL")
		}
		return line, nil
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("cannot read strm file: %w", err)
	}

	return "", fmt.Errorf("strm file is empty")
}
