package directstream

import (
	"context"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"seanime/internal/library/anime"
	"seanime/internal/mkvparser"
	"seanime/internal/player"
	httputil "seanime/internal/util/http"
	"seanime/internal/util/netproxy"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/samber/mo"
)

const (
	cdnMaxRetryAttempts  = 6 // Initial request + 5 retries
	cdnInitialRetryDelay = 2 * time.Second
	cdnMaxRetryDelay     = 30 * time.Second

	minTapProbeThreshold int64 = 4 * 1024
	tailTapProbeWindow   int64 = 1024 * 1024
	tailTapProbeMinSize  int64 = 2 * 1024 * 1024
)

// httpBaseStream holds shared state and logic for HTTP URL-based streams (debrid, URL, nakama).
type httpBaseStream struct {
	*BaseStream
	streamUrl           string
	streamUrlMu         sync.RWMutex
	refreshStreamUrl    func() (string, error)
	refreshMu           sync.Mutex
	contentLength       int64
	filepath            string
	localFile           *anime.LocalFile
	requestHeaders      http.Header
	headResponseHeaders http.Header
	httpStream          *httputil.FileStream // Shared file-backed cache for multiple readers
	cacheMu             sync.RWMutex         // Protects httpStream access
	tapMu               sync.Mutex
	activeTapStart      int64
	activeTapGen        int64
	hasActiveTap        bool
}

var videoProxyClient = &http.Client{
	Transport: &http.Transport{
		Proxy:                 netproxy.Func,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   10,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ForceAttemptHTTP2:     false, // Fixes issues on Linux
		ResponseHeaderTimeout: 30 * time.Second,
	},
}

// Headers that should not be forwarded to the CDN
var proxyHopHeaders = map[string]bool{
	"Host":                true,
	"Accept":              true,
	"Accept-Encoding":     true,
	"Range":               true,
	"Connection":          true,
	"Proxy-Connection":    true,
	"Keep-Alive":          true,
	"Proxy-Authenticate":  true,
	"Proxy-Authorization": true,
	"Te":                  true,
	"Trailer":             true,
	"Transfer-Encoding":   true,
	"Upgrade":             true,
	"Cookie":              true,
	"Authorization":       true,
	"X-Seanime-Token":     true,
}

func (s *httpBaseStream) applyReqHeaders(dst http.Header) {
	overrideHeaders(dst, s.requestHeaders)
}

func (s *httpBaseStream) applyHeadRespHeaders(dst http.Header) {
	overrideHeaders(dst, s.headResponseHeaders)
}

func (s *httpBaseStream) getStreamUrl() string {
	s.streamUrlMu.RLock()
	defer s.streamUrlMu.RUnlock()
	return s.streamUrl
}

func (s *httpBaseStream) setStreamUrl(url string) {
	s.streamUrlMu.Lock()
	defer s.streamUrlMu.Unlock()
	s.streamUrl = url
}

func (s *httpBaseStream) refreshStreamUrlAfter(current string) (string, error) {
	if s.refreshStreamUrl == nil {
		return "", nil
	}
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	if s.getStreamUrl() != current {
		return s.getStreamUrl(), nil
	}
	newUrl, err := s.refreshStreamUrl()
	if err != nil || newUrl == "" {
		return "", err
	}
	s.setStreamUrl(newUrl)
	return newUrl, nil
}

func (s *httpBaseStream) newMetadataReader() (io.ReadSeekCloser, error) {
	r, err := httputil.NewLazyHttpReadSeekerFromURLWithHeaders(s.getStreamUrl(), s.requestHeaders)
	if err != nil {
		return nil, err
	}
	if s.contentLength > 0 {
		r.WithSize(s.contentLength)
	}
	if s.manager != nil && s.manager.playbackCtx != nil {
		r.WithContext(s.manager.playbackCtx)
	}
	return r, nil
}

type fileStreamCachingReader struct {
	inner  io.ReadSeekCloser
	fs     *httputil.FileStream
	offset int64
}

func newFileStreamCachingReader(inner io.ReadSeekCloser, fs *httputil.FileStream) io.ReadSeekCloser {
	if fs == nil {
		return inner
	}
	return &fileStreamCachingReader{
		inner: inner,
		fs:    fs,
	}
}

func (r *fileStreamCachingReader) Read(p []byte) (int, error) {
	start := r.offset
	n, err := r.inner.Read(p)
	if n > 0 {
		_ = r.fs.WriteRange(start, p[:n])
		r.offset += int64(n)
	}
	return n, err
}

func (r *fileStreamCachingReader) Seek(offset int64, whence int) (int64, error) {
	pos, err := r.inner.Seek(offset, whence)
	if err == nil {
		r.offset = pos
	}
	return pos, err
}

func (r *fileStreamCachingReader) Close() error {
	return r.inner.Close()
}

func (s *httpBaseStream) LoadContentType() string {
	s.contentTypeOnce.Do(func() {
		streamUrl := s.getStreamUrl()
		info, ok := s.manager.FetchStreamInfoWithHeaders(streamUrl, s.requestHeaders)
		if !ok {
			s.logger.Warn().Str("url", streamUrl).Msg("directstream(http): Failed to fetch stream info for content type")
			return
		}
		s.logger.Debug().Str("url", streamUrl).Str("contentType", info.ContentType).Int64("contentLength", info.ContentLength).Msg("directstream(http): Fetched content type and length")
		s.contentType = info.ContentType
		if s.contentType == "application/force-download" {
			s.contentType = "application/octet-stream"
		}
		s.contentLength = info.ContentLength

		s.cacheMu.RLock()
		hasStream := s.httpStream != nil
		s.cacheMu.RUnlock()
		if !hasStream {
			_ = s.initializeStream()
		}
	})

	return s.contentType
}

// Close cleans up the HTTP cache and other resources
func (s *httpBaseStream) Close() error {
	s.tapMu.Lock()
	s.hasActiveTap = false
	s.activeTapStart = 0
	s.activeTapGen = 0
	s.tapMu.Unlock()

	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()

	s.logger.Debug().Msg("directstream(http): Closing HTTP cache")

	if s.httpStream != nil {
		if err := s.httpStream.Close(); err != nil {
			s.logger.Error().Err(err).Msg("directstream(http): Failed to close HTTP cache")
			return err
		}
		s.httpStream = nil
	}

	s.logger.Debug().Msg("directstream(http): HTTP cache closed successfully")

	return nil
}

// Terminate overrides BaseStream.Terminate to also clean up the HTTP cache
func (s *httpBaseStream) Terminate() {
	// Clean up HTTP cache first
	if err := s.Close(); err != nil {
		s.logger.Error().Err(err).Msg("directstream(http): Failed to clean up HTTP cache during termination")
	}

	// Call the base implementation
	s.BaseStream.Terminate()
}

// loadPlaybackInfo is called by concrete types, passing their own PlaybackType.
func (s *httpBaseStream) loadPlaybackInfo(streamType player.PlaybackType) (ret *player.PlaybackInfo, err error) {
	s.playbackInfoOnce.Do(func() {
		if s.getStreamUrl() == "" {
			ret = &player.PlaybackInfo{}
			err = fmt.Errorf("stream url is not set")
			s.playbackInfoErr = err
			return
		}

		id := uuid.New().String()

		var entryListData *anime.EntryListData
		if animeCollection, ok := s.manager.animeCollection.Get(); ok {
			if listEntry, ok := animeCollection.GetListEntryFromAnimeId(s.media.ID); ok {
				entryListData = anime.NewEntryListData(listEntry)
			}
		}

		contentType := s.LoadContentType()

		streamURL := "{{SERVER_URL}}/api/v1/directstream/stream?id=" + id + s.manager.GetHMACTokenQueryParam("/api/v1/directstream/stream", "&")
		playbackInfo := player.PlaybackInfo{
			ID:                id,
			PlaybackType:      streamType,
			PlaybackURI:       streamURL,
			StreamPath:        s.filepath,
			MimeType:          contentType,
			StreamURL:         streamURL,
			ContentLength:     s.contentLength, // loaded by LoadContentType
			MkvMetadata:       nil,
			MkvMetadataParser: mo.None[*mkvparser.MetadataParser](),
			Episode:           s.episode,
			Media:             s.media,
			EntryListData:     entryListData,
			LocalFile:         s.localFile,
		}

		if s.localFile != nil && s.shouldProcessMediaOnServer() {
			playbackInfo.SubtitleTracks = loadLocalSubtitleTracksForPath(s.logger, s.localFile.Path)
		}

		// VideoCore needs server-side MKV metadata and subtitle extraction.
		// MpvCore only needs the byte proxy; libmpv probes and demuxes the stream.
		if s.shouldProcessMediaOnServer() &&
			(isEbmlContent(contentType) || contentType == "application/octet-stream" || contentType == "application/force-download") {
			reader, readErr := s.newMetadataReader()
			if readErr != nil {
				err = fmt.Errorf("failed to create reader for stream url: %w", readErr)
				s.logger.Error().Err(readErr).Msg("directstream(http): Failed to create reader for stream url")
				s.playbackInfoErr = err
				return
			}
			s.cacheMu.RLock()
			fs := s.httpStream
			s.cacheMu.RUnlock()
			reader = newFileStreamCachingReader(reader, fs)
			defer reader.Close() // Close this specific reader instance

			_, _ = reader.Seek(0, io.SeekStart)
			s.logger.Trace().Msgf("directstream(http): Loading metadata for stream url: %s", s.getStreamUrl())

			parser := mkvparser.NewMetadataParser(reader, s.logger)
			metadataCtx := s.manager.playbackCtx
			if metadataCtx == nil {
				metadataCtx = context.Background()
			}
			metadata := parser.GetMetadata(metadataCtx)
			if metadata.Error != nil {
				err = fmt.Errorf("failed to get metadata: %w", metadata.Error)
				s.logger.Error().Err(metadata.Error).Msg("directstream(http): Failed to get metadata")
				s.playbackInfoErr = err
				return
			}

			playbackInfo.MkvMetadata = metadata
			playbackInfo.MkvMetadataParser = mo.Some(parser)
		}

		s.playbackInfo = &playbackInfo
	})

	return s.playbackInfo, s.playbackInfoErr
}

func (s *httpBaseStream) startTappedSubtitlesIfCached(outer Stream) {
	s.cacheMu.RLock()
	fs := s.httpStream
	s.cacheMu.RUnlock()
	if fs == nil || !fs.IsRangeAvailable(0, 0) {
		return
	}
	s.ensureTappedSubtitles(outer, httputil.Range{Start: 0, Length: s.contentLength})
}

func (s *httpBaseStream) isSmallProbeRange(ra httputil.Range) bool {
	if ra.Length > 0 && ra.Length <= minTapProbeThreshold {
		if ra.Start > 0 || s.contentLength <= 0 || ra.Length < s.contentLength {
			return true
		}
	}
	if s.contentLength > tailTapProbeMinSize && ra.Start >= s.contentLength-tailTapProbeWindow {
		return true
	}
	return false
}

func (s *httpBaseStream) ensureTappedSubtitles(outer Stream, ra httputil.Range) {
	if !s.shouldProcessMediaOnServer() || s.playbackInfo == nil {
		return
	}
	if _, ok := s.playbackInfo.MkvMetadataParser.Get(); !ok {
		return
	}
	if s.playbackInfo.MkvMetadata == nil || len(s.playbackInfo.MkvMetadata.SubtitleTracks) == 0 {
		return
	}
	if s.manager == nil || s.manager.playbackCtx == nil {
		return
	}
	if s.isSmallProbeRange(ra) {
		return
	}

	s.cacheMu.RLock()
	fs := s.httpStream
	s.cacheMu.RUnlock()
	if fs == nil {
		return
	}

	s.tapMu.Lock()
	defer s.tapMu.Unlock()

	if s.hasActiveTap {
		tapAlive := false
		if s.activeSubtitleStreams != nil {
			s.activeSubtitleStreams.Range(func(_ string, sub *SubtitleStream) bool {
				if sub.request.generation == s.activeTapGen {
					tapAlive = true
					return false
				}
				return true
			})
		}
		if tapAlive {
			if ra.Start == s.activeTapStart {
				return
			}
			if ra.Start > s.activeTapStart {
				if pieceEnd, ok := fs.PieceEnd(s.activeTapStart); ok && ra.Start <= pieceEnd+1 {
					return
				}
			}
		}
	}

	subReader, err := fs.NewReader()
	if err != nil {
		s.logger.Warn().Err(err).Int64("offset", ra.Start).Msg("directstream(http): Failed to create tapped subtitle reader")
		return
	}

	request := s.beginSubtitleSeek(0)
	s.activeTapStart = ra.Start
	s.activeTapGen = request.generation
	s.hasActiveTap = true

	// Run extraction asynchronously so WriteAndFlush is never blocked waiting on itself.
	go s.startSubtitleStreamP(outer, s.manager.playbackCtx, subReader, ra.Start, 0, request)
}

func writeCDNError(w http.ResponseWriter, statusCode int, retryAfter time.Duration) {
	if statusCode == http.StatusTooManyRequests && retryAfter > 0 {
		secs := int(math.Ceil(retryAfter.Seconds()))
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
	}
	http.Error(w, fmt.Sprintf("CDN error: %d", statusCode), statusCode)
}

// getStreamHandler is called by concrete types, passing themselves as the Stream interface
// so that subtitle streaming uses the correct outer stream.
func (s *httpBaseStream) getStreamHandler(outer Stream) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.getStreamUrl() == "" {
			s.logger.Error().Msg("directstream(http): No URL to stream")
			http.Error(w, "No URL to stream", http.StatusNotFound)
			return
		}

		if r.Method == http.MethodHead {
			s.logger.Trace().Msg("directstream(http): Handling HEAD request")

			fileSize := s.contentLength
			w.Header().Set("Content-Length", fmt.Sprintf("%d", fileSize))
			w.Header().Set("Content-Type", s.LoadContentType())
			w.Header().Set("Accept-Ranges", "bytes")
			s.applyHeadRespHeaders(w.Header())
			w.WriteHeader(http.StatusOK)
			return
		}

		rangeHeader := r.Header.Get("Range")

		if err := s.initializeStream(); err != nil {
			if cooldownErr := httputil.CheckHostCooldown(s.streamUrl); cooldownErr != nil {
				writeCDNError(w, http.StatusTooManyRequests, httputil.RetryAfterFromError(cooldownErr))
				return
			}
			s.logger.Error().Err(err).Msg("directstream(http): Failed to initialize FileStream")
			http.Error(w, "Failed to initialize FileStream", http.StatusInternalServerError)
			return
		}

		reader, err := s.getReader()
		if err != nil {
			s.logger.Error().Err(err).Msg("directstream(http): Failed to create reader for stream url")
			http.Error(w, "Failed to create reader for stream url", http.StatusInternalServerError)
			return
		}
		defer reader.Close()

		if isThumbnailRequest(r) {
			ra, ok := handleRange(w, r, reader, s.filename, s.contentLength)
			if !ok {
				return
			}
			serveContentRange(w, r, r.Context(), reader, s.filename, s.contentLength, s.contentType, ra)
			return
		}

		ra, ok := handleRange(w, r, reader, s.filename, s.contentLength)
		if !ok {
			return
		}

		s.cacheMu.RLock()
		fs := s.httpStream
		s.cacheMu.RUnlock()
		if fs != nil && ra.Length > 0 && fs.IsRangeAvailable(ra.Start, ra.Start+ra.Length-1) {
			s.ensureTappedSubtitles(outer, ra)
			serveContentRange(w, r, r.Context(), reader, s.filename, s.contentLength, s.contentType, ra)
			return
		}

		if err := httputil.CheckHostCooldown(s.streamUrl); err != nil {
			writeCDNError(w, http.StatusTooManyRequests, httputil.RetryAfterFromError(err))
			return
		}

		// Use the client's request context so the CDN request is cancelled when the client disconnects
		resp, err := s.doCDNRequest(r, rangeHeader)
		if err != nil {
			s.logger.Error().Err(err).Str("range", rangeHeader).Msg("directstream(http): CDN proxy request failed")
			http.Error(w, "Failed to proxy request", http.StatusInternalServerError)
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusTooManyRequests {
			retryAfter := httputil.RecordRateLimit(s.streamUrl, resp.Header)
			s.logger.Warn().Int("status", resp.StatusCode).Str("range", rangeHeader).Dur("retryAfter", retryAfter).Msg("directstream(http): CDN rate limited")
			writeCDNError(w, http.StatusTooManyRequests, retryAfter)
			return
		}

		// Reject non-2xx CDN responses to avoid corrupting the file cache
		if resp.StatusCode >= 300 {
			s.logger.Error().Int("status", resp.StatusCode).Str("range", rangeHeader).Msg("directstream(http): CDN returned non-2xx status")
			http.Error(w, fmt.Sprintf("CDN error: %d", resp.StatusCode), resp.StatusCode)
			return
		}

		// A ranged request must be answered with the matching partial content,
		// otherwise the body would be written to the cache at the wrong offset
		if rangeHeader != "" {
			if resp.StatusCode != http.StatusPartialContent {
				s.logger.Error().Int("status", resp.StatusCode).Str("range", rangeHeader).Msg("directstream(http): CDN ignored range request")
				http.Error(w, "CDN did not honor range request", http.StatusBadGateway)
				return
			}
			contentRange := resp.Header.Get("Content-Range")
			if !strings.HasPrefix(contentRange, fmt.Sprintf("bytes %d-", ra.Start)) {
				s.logger.Error().Str("contentRange", contentRange).Str("range", rangeHeader).Msg("directstream(http): CDN returned mismatched Content-Range")
				http.Error(w, "CDN returned mismatched range", http.StatusBadGateway)
				return
			}
		}

		// Copy response headers
		for key, values := range resp.Header {
			if http.CanonicalHeaderKey(key) == "Set-Cookie" {
				continue
			}
			for _, value := range values {
				w.Header().Set(key, value)
			}
		}

		w.Header().Set("Content-Type", s.LoadContentType()) // overwrite the type
		w.WriteHeader(resp.StatusCode)

		s.ensureTappedSubtitles(outer, ra)

		if err := s.httpStream.WriteAndFlush(resp.Body, w, ra.Start); err != nil {
			s.logger.Warn().Err(err).Str("range", rangeHeader).Msg("directstream(http): WriteAndFlush error")
		}
	})
}

func (s *httpBaseStream) doCDNRequest(r *http.Request, rangeHeader string) (*http.Response, error) {
	streamUrl := s.getStreamUrl()
	for attempt := 0; attempt < cdnMaxRetryAttempts; attempt++ {
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, streamUrl, nil)
		if err != nil {
			return nil, err
		}

		req.Header.Set("Accept", "*/*")
		if rangeHeader != "" {
			req.Header.Set("Range", rangeHeader)
		}

		// Only forward safe headers to avoid conflicts with the CDN
		for key, values := range r.Header {
			if proxyHopHeaders[http.CanonicalHeaderKey(key)] {
				continue
			}
			for _, value := range values {
				req.Header.Add(key, value)
			}
		}
		s.applyReqHeaders(req.Header)

		resp, err := videoProxyClient.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusTooManyRequests || attempt == cdnMaxRetryAttempts-1 {
			return resp, nil
		}

		delay := cdnRetryDelay(attempt, resp.Header.Get("Retry-After"))
		s.logger.Warn().
			Int("attempt", attempt+1).
			Dur("delay", delay).
			Str("range", rangeHeader).
			Msg("directstream(http): CDN rate limited, retrying")
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		_ = resp.Body.Close()

		if !sleepWithContext(r.Context(), delay) {
			return nil, r.Context().Err()
		}

		if newUrl, err := s.refreshStreamUrlAfter(streamUrl); err != nil {
			s.logger.Warn().Err(err).Msg("directstream(http): Failed to refresh stream URL")
		} else if newUrl != "" {
			streamUrl = newUrl
		}
	}

	return nil, fmt.Errorf("directstream(http): CDN rate limit retries exhausted")
}

func cdnRetryDelay(attempt int, retryAfter string) time.Duration {
	if delay, ok := parseRetryAfter(retryAfter, time.Now()); ok {
		if delay > cdnMaxRetryDelay {
			return cdnMaxRetryDelay
		}
		return delay
	}

	delay := cdnInitialRetryDelay << attempt
	if delay <= 0 || delay > cdnMaxRetryDelay {
		delay = cdnMaxRetryDelay
	}
	half := delay / 2
	if half <= 0 {
		return delay
	}
	return half + time.Duration(rand.Int63n(int64(half)))
}

func parseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds < 0 {
			return 0, false
		}
		return time.Duration(seconds) * time.Second, true
	}
	if t, err := http.ParseTime(value); err == nil {
		return max(t.Sub(now), 0), true
	}
	return 0, false
}

func sleepWithContext(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return true
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// initializeStream creates the HTTP cache for this stream if it doesn't exist
func (s *httpBaseStream) initializeStream() error {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()

	if s.httpStream != nil {
		return nil // Already initialized
	}

	streamUrl := s.getStreamUrl()
	if streamUrl == "" {
		return fmt.Errorf("stream URL is not set")
	}

	// Get content length first
	if s.contentLength == 0 {
		info, ok := s.manager.FetchStreamInfoWithHeaders(streamUrl, s.requestHeaders)
		if !ok {
			return fmt.Errorf("failed to fetch stream info")
		}
		s.contentLength = info.ContentLength
	}

	s.logger.Debug().Msgf("directstream(http): Initializing FileStream for stream URL: %s", streamUrl)

	// Create a file-backed stream with the known content length
	cache, err := httputil.NewFileStream(s.manager.playbackCtx, s.logger, s.contentLength)
	if err != nil {
		return fmt.Errorf("failed to create FileStream: %w", err)
	}

	s.httpStream = cache

	s.logger.Debug().Msgf("directstream(http): FileStream initialized")

	return nil
}

func (s *httpBaseStream) getReader() (io.ReadSeekCloser, error) {
	if err := s.initializeStream(); err != nil {
		return nil, err
	}

	s.cacheMu.RLock()
	defer s.cacheMu.RUnlock()

	if s.httpStream == nil {
		return nil, fmt.Errorf("FileStream not initialized")
	}

	return s.httpStream.NewReader()
}
