package torrin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"seanime/internal/debrid/debrid"
	"seanime/internal/util"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

type (
	Torrin struct {
		baseUrl string
		apiKey  string
		client  *http.Client
		logger  *zerolog.Logger
	}

	Job struct {
		ID         string   `json:"id"`
		InfoHash   string   `json:"info_hash"`
		Name       string   `json:"name"`
		Status     string   `json:"status"`
		Progress   float64  `json:"progress"`
		Files      []File   `json:"files"`
		StreamURLs []Stream `json:"stream_urls"`
		CreatedAt  string   `json:"created_at"`
	}

	File struct {
		Index int    `json:"index"`
		Name  string `json:"name"`
		Size  int64  `json:"size"`
	}

	Stream struct {
		FileName  string `json:"file_name"`
		Size      int64  `json:"size"`
		SignedURL string `json:"signed_url"`
	}
)

func NewTorrin(logger *zerolog.Logger, baseUrl string) debrid.Provider {
	return &Torrin{
		baseUrl: strings.TrimRight(baseUrl, "/"),
		client:  &http.Client{Timeout: 30 * time.Second},
		logger:  logger,
	}
}

func (t *Torrin) GetSettings() debrid.Settings {
	return debrid.Settings{ID: "torrin", Name: "Torrin"}
}

func (t *Torrin) Authenticate(apiKey string) error {
	t.apiKey = apiKey
	if t.baseUrl == "" {
		return fmt.Errorf("%w: server URL is required", debrid.ErrFailedToAuthenticate)
	}
	if _, err := t.do(context.Background(), http.MethodGet, "/api/me", nil, ""); err != nil {
		return fmt.Errorf("%w: %v", debrid.ErrFailedToAuthenticate, err)
	}
	return nil
}

func (t *Torrin) do(ctx context.Context, method, path string, body []byte, contentType string) ([]byte, error) {
	if t.apiKey == "" {
		return nil, debrid.ErrNotAuthenticated
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, t.baseUrl+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+t.apiKey)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := t.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("torrin: %s %s returned %d: %s", method, path, res.StatusCode, strings.TrimSpace(string(data)))
	}
	return data, nil
}

func (t *Torrin) add(input string) (*Job, error) {
	data, err := t.do(context.Background(), http.MethodPost, "/api/add", []byte(input), "text/plain")
	if err != nil {
		return nil, err
	}
	var job Job
	if err := json.Unmarshal(data, &job); err != nil {
		return nil, err
	}
	return &job, nil
}

func (t *Torrin) AddTorrent(opts debrid.AddTorrentOptions) (string, error) {
	input := opts.MagnetLink
	if input == "" {
		input = opts.InfoHash
	}
	if input == "" {
		return "", errors.New("torrin: magnet link or info hash is required")
	}
	job, err := t.add(input)
	if err != nil {
		return "", err
	}
	if job.ID == "" {
		return "", errors.New("torrin: missing job id")
	}
	return job.ID, nil
}

func (t *Torrin) getJob(ctx context.Context, id string) (*Job, error) {
	data, err := t.do(ctx, http.MethodGet, "/api/jobs/"+id, nil, "")
	if err != nil {
		return nil, err
	}
	var job Job
	if err := json.Unmarshal(data, &job); err != nil {
		return nil, err
	}
	return &job, nil
}

func (t *Torrin) GetTorrent(id string) (*debrid.TorrentItem, error) {
	job, err := t.getJob(context.Background(), id)
	if err != nil {
		return nil, err
	}
	return t.toTorrentItem(job), nil
}

func (t *Torrin) GetTorrents() ([]*debrid.TorrentItem, error) {
	data, err := t.do(context.Background(), http.MethodGet, "/api/jobs", nil, "")
	if err != nil {
		return nil, err
	}
	var jobs []*Job
	if err := json.Unmarshal(data, &jobs); err != nil {
		return nil, err
	}
	ret := make([]*debrid.TorrentItem, 0, len(jobs))
	for _, job := range jobs {
		ret = append(ret, t.toTorrentItem(job))
	}
	return ret, nil
}

func (t *Torrin) DeleteTorrent(id string) error {
	_, err := t.do(context.Background(), http.MethodDelete, "/api/jobs/"+id, nil, "")
	return err
}

func (t *Torrin) GetTorrentInfo(opts debrid.GetTorrentInfoOptions) (*debrid.TorrentInfo, error) {
	input := opts.MagnetLink
	if input == "" {
		input = opts.InfoHash
	}
	job, err := t.add(input)
	if err != nil {
		return nil, err
	}
	ret := &debrid.TorrentInfo{
		ID:    new(job.ID),
		Name:  job.Name,
		Hash:  job.InfoHash,
		Files: make([]*debrid.TorrentItemFile, 0, len(job.Files)),
	}
	for _, file := range job.Files {
		ret.Files = append(ret.Files, &debrid.TorrentItemFile{
			ID:    strconv.Itoa(file.Index),
			Index: file.Index,
			Name:  file.Name,
			Path:  file.Name,
			Size:  file.Size,
		})
		ret.Size += file.Size
	}
	return ret, nil
}

func (t *Torrin) GetInstantAvailability(_ []string) map[string]debrid.TorrentItemInstantAvailability {
	return map[string]debrid.TorrentItemInstantAvailability{}
}

func (t *Torrin) GetTorrentStreamUrl(ctx context.Context, opts debrid.StreamTorrentOptions, itemCh chan debrid.TorrentItem) (string, error) {
	for {
		job, err := t.getJob(ctx, opts.ID)
		if err != nil {
			return "", err
		}
		item := t.toTorrentItem(job)
		if itemCh != nil {
			select {
			case itemCh <- *item:
			default:
			}
		}
		if len(job.StreamURLs) > 0 {
			stream, ok := selectStream(job, opts.FileId)
			if ok {
				return stream.SignedURL, nil
			}
		}
		if job.Status == "failed" {
			return "", fmt.Errorf("torrin: job failed")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func (t *Torrin) GetTorrentDownloadUrl(opts debrid.DownloadTorrentOptions) (string, error) {
	job, err := t.getJob(context.Background(), opts.ID)
	if err != nil {
		return "", err
	}
	stream, ok := selectStream(job, opts.FileId)
	if !ok {
		return "", errors.New("torrin: stream not ready")
	}
	return stream.SignedURL, nil
}

func selectStream(job *Job, fileId string) (Stream, bool) {
	if job == nil || len(job.StreamURLs) == 0 {
		return Stream{}, false
	}
	if fileId != "" {
		if index, err := strconv.Atoi(fileId); err == nil {
			for _, file := range job.Files {
				if file.Index == index {
					for _, stream := range job.StreamURLs {
						if stream.FileName == file.Name {
							return stream, true
						}
					}
				}
			}
		}
	}
	for _, file := range job.Files {
		if !util.IsValidVideoExtension(filepath.Ext(file.Name)) {
			continue
		}
		for _, stream := range job.StreamURLs {
			if stream.FileName == file.Name {
				return stream, true
			}
		}
	}
	for _, stream := range job.StreamURLs {
		if stream.SignedURL != "" {
			return stream, true
		}
	}
	return Stream{}, false
}

func (t *Torrin) toTorrentItem(job *Job) *debrid.TorrentItem {
	status := debrid.TorrentItemStatusOther
	switch job.Status {
	case "pending", "queued", "downloading", "processing", "publishing":
		status = debrid.TorrentItemStatusDownloading
	case "seeding":
		status = debrid.TorrentItemStatusSeeding
	case "complete":
		status = debrid.TorrentItemStatusCompleted
	case "failed":
		status = debrid.TorrentItemStatusError
	}
	var size int64
	files := make([]*debrid.TorrentItemFile, 0, len(job.Files))
	for _, file := range job.Files {
		size += file.Size
		files = append(files, &debrid.TorrentItemFile{
			ID:    strconv.Itoa(file.Index),
			Index: file.Index,
			Name:  file.Name,
			Path:  file.Name,
			Size:  file.Size,
		})
	}
	return &debrid.TorrentItem{
		ID:                   job.ID,
		Name:                 job.Name,
		Hash:                 job.InfoHash,
		Size:                 size,
		FormattedSize:        util.Bytes(uint64(size)),
		CompletionPercentage: int(job.Progress * 100),
		Status:               status,
		AddedAt:              job.CreatedAt,
		IsReady:              len(job.StreamURLs) > 0,
		Files:                files,
	}
}
