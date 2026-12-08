package directstream

import (
	"context"
	"fmt"
	"net/http"
	"seanime/internal/api/anilist"
	hibiketorrent "seanime/internal/extension/hibike/torrent"
	"seanime/internal/library/anime"
	"seanime/internal/mkvparser"
	"seanime/internal/player"
	"seanime/internal/util/result"

	"github.com/samber/mo"
)

////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
// Debrid
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

var _ Stream = (*DebridStream)(nil)

// DebridStream is a stream sourced from a debrid provider.
type DebridStream struct {
	httpBaseStream
	torrent       *hibiketorrent.AnimeTorrent
	streamReadyCh chan struct{} // Closed by the initiator when the stream URL is resolved
}

func (s *DebridStream) Type() player.PlaybackType {
	return player.PlaybackTypeDebrid
}

func (s *DebridStream) LoadPlaybackInfo() (*player.PlaybackInfo, error) {
	return s.httpBaseStream.loadPlaybackInfo(s.Type())
}

func (s *DebridStream) GetStreamHandler() http.Handler {
	return s.httpBaseStream.getStreamHandler(s)
}

func (s *DebridStream) GetAttachmentByName(filename string) (*mkvparser.AttachmentInfo, bool) {
	return getAttachmentByName(s.manager.playbackCtx, s, filename)
}

type PlayDebridStreamOptions struct {
	StreamUrl    string
	MediaId      int
	AnidbEpisode string // Anizip episode
	Media        *anilist.BaseAnime
	Torrent      *hibiketorrent.AnimeTorrent // Selected torrent
	FileId       string                      // File ID or index
	UserAgent    string
	ClientId     string
	AutoSelect   bool
	// RefreshStreamUrl fetches a fresh provider download URL after the CDN rate limits a request.
	RefreshStreamUrl func() (string, error)
}

func (m *Manager) newDebridStream(filepath string, opts PlayDebridStreamOptions) (*DebridStream, error) {
	episodeCollection, err := anime.NewEpisodeCollection(anime.NewEpisodeCollectionOptions{
		AnimeMetadata:       nil,
		Media:               opts.Media,
		MetadataProviderRef: m.metadataProviderRef,
		Logger:              m.Logger,
	})
	if err != nil {
		return nil, fmt.Errorf("cannot play local file, could not create episode collection: %w", err)
	}

	episode, ok := episodeCollection.FindEpisodeByAniDB(opts.AnidbEpisode)
	if !ok {
		return nil, fmt.Errorf("cannot play debrid stream, could not find episode: %s", opts.AnidbEpisode)
	}

	return &DebridStream{
		torrent: opts.Torrent,
		httpBaseStream: httpBaseStream{
			streamUrl:        opts.StreamUrl,
			refreshStreamUrl: opts.RefreshStreamUrl,
			filepath:         filepath,
			BaseStream: &BaseStream{
				manager:               m,
				logger:                m.Logger,
				clientId:              opts.ClientId,
				media:                 opts.Media,
				filename:              "",
				episode:               episode,
				episodeCollection:     episodeCollection,
				subtitleEventCache:    result.NewMap[string, *mkvparser.SubtitleEvent](),
				activeSubtitleStreams: result.NewMap[string, *SubtitleStream](),
			},
		},
		streamReadyCh: make(chan struct{}),
	}, nil
}

// PlayDebridStream is used by a module to load a new debrid stream.
func (m *Manager) PlayDebridStream(ctx context.Context, filepath string, opts PlayDebridStreamOptions) error {
	stream, err := m.newDebridStream(filepath, opts)
	if err != nil {
		return err
	}

	go func() {
		m.loadStream(stream)
	}()

	return nil
}

// PlayDebridStreamForExternal prepares a debrid stream behind the local retrying proxy.
// The returned playback info can be sent to an external player instead of the raw CDN URL.
func (m *Manager) PlayDebridStreamForExternal(filepath string, opts PlayDebridStreamOptions) (*player.PlaybackInfo, error) {
	stream, err := m.newDebridStream(filepath, opts)
	if err != nil {
		return nil, err
	}
	stream.setPlaybackTarget(PlaybackTargetMpvCore)

	playbackCtx, cancel := context.WithCancel(context.Background())
	stream.setPlaybackCancelFunc(cancel)

	m.playbackMu.Lock()
	previousStream, previousCancel, _ := m.releaseCurrentStreamLocked(nil)
	m.clearPreparationLocked()
	m.clearCurrentPlaybackIdentityLocked()
	m.currentStream = mo.Some[Stream](stream)
	m.playbackCtx = playbackCtx
	m.playbackCtxCancelFunc = cancel
	m.currentPlaybackTarget = PlaybackTargetMpvCore
	m.playbackMu.Unlock()

	m.cancelAndTerminateStream(previousStream, previousCancel)

	playbackInfo, err := stream.LoadPlaybackInfo()
	if err != nil {
		m.unloadStream(stream)
		return nil, err
	}

	m.playbackMu.Lock()
	if !m.isCurrentStreamLocked(stream) {
		m.playbackMu.Unlock()
		return nil, fmt.Errorf("debrid stream was replaced while preparing")
	}
	m.currentPlaybackId = playbackInfo.ID
	m.currentPlaybackClient = stream.ClientId()
	m.playbackMu.Unlock()

	return playbackInfo, nil
}
