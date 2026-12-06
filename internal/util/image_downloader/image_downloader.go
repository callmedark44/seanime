package image_downloader

import (
	"fmt"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"seanime/internal/util"
	"seanime/internal/util/limiter"
	"seanime/internal/util/netproxy"
	"sync"
	"time"

	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

const (
	RegistryFilename         = "registry.json"
	imageDownloadMaxAttempts = 3
)

var (
	imageDownloadRetryDelay = time.Second
	imageDownloadClient     = &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			Proxy: netproxy.Func,
		},
	}
)

type (
	ImageDownloader struct {
		downloadDir   string
		registry      Registry
		cancelChannel chan struct{}
		logger        *zerolog.Logger
		actionMu      sync.Mutex
		registryMu    sync.Mutex
	}

	Registry struct {
		content      *RegistryContent
		logger       *zerolog.Logger
		registryPath string
		mu           sync.Mutex
	}
	RegistryContent struct {
		UrlToId map[string]string `json:"url_to_id"`
		IdToUrl map[string]string `json:"id_to_url"`
		IdToExt map[string]string `json:"id_to_ext"`
	}
)

func NewImageDownloader(downloadDir string, logger *zerolog.Logger) *ImageDownloader {
	_ = os.MkdirAll(downloadDir, os.ModePerm)

	return &ImageDownloader{
		downloadDir: downloadDir,
		logger:      logger,
		registry: Registry{
			logger:       logger,
			registryPath: filepath.Join(downloadDir, RegistryFilename),
			content:      &RegistryContent{},
		},
		cancelChannel: make(chan struct{}),
	}
}

// DownloadImages downloads multiple images concurrently.
func (id *ImageDownloader) DownloadImages(urls []string) (err error) {
	id.cancelChannel = make(chan struct{})

	if err = id.registry.setup(); err != nil {
		return
	}

	rateLimiter := limiter.NewLimiter(1*time.Second, 10)
	var wg sync.WaitGroup
	for _, url := range urls {
		wg.Add(1)
		go func(url string) {
			defer wg.Done()
			select {
			case <-id.cancelChannel:
				id.logger.Warn().Msg("image downloader: Download process canceled")
				return
			default:
				rateLimiter.Wait()
				id.downloadImage(url)
			}
		}(url)
	}
	wg.Wait()

	if err = id.registry.save(urls); err != nil {
		return
	}

	return
}

func (id *ImageDownloader) DeleteDownloads() {
	id.actionMu.Lock()
	defer id.actionMu.Unlock()

	id.registryMu.Lock()
	defer id.registryMu.Unlock()

	_ = os.RemoveAll(id.downloadDir)
	id.registry.content = &RegistryContent{}
}

// CancelDownload cancels the download process.
func (id *ImageDownloader) CancelDownload() {
	close(id.cancelChannel)
}

func (id *ImageDownloader) GetImageFilenameByUrl(url string) (filename string, ok bool) {
	id.actionMu.Lock()
	defer id.actionMu.Unlock()

	id.registryMu.Lock()
	defer id.registryMu.Unlock()

	if err := id.registry.setup(); err != nil {
		return
	}

	var imgID string
	imgID, ok = id.registry.content.UrlToId[url]
	if !ok {
		return
	}

	filename = imgID + "." + id.registry.content.IdToExt[imgID]
	return
}

// GetImageFilenamesByUrls returns a map of URLs to image filenames.
//
//	e.g., {"url1": "filename1.png", "url2": "filename2.jpg"}
func (id *ImageDownloader) GetImageFilenamesByUrls(urls []string) (ret map[string]string, err error) {
	id.actionMu.Lock()
	defer id.actionMu.Unlock()

	id.registryMu.Lock()
	defer id.registryMu.Unlock()

	ret = make(map[string]string)

	if err = id.registry.setup(); err != nil {
		return nil, err
	}

	for _, url := range urls {
		imgID, ok := id.registry.content.UrlToId[url]
		if !ok {
			continue
		}

		ret[url] = imgID + "." + id.registry.content.IdToExt[imgID]
	}
	return
}

func (id *ImageDownloader) DeleteImagesByUrls(urls []string) (err error) {
	id.actionMu.Lock()
	defer id.actionMu.Unlock()

	id.registryMu.Lock()
	defer id.registryMu.Unlock()

	if err = id.registry.setup(); err != nil {
		return
	}

	for _, url := range urls {
		imgID, ok := id.registry.content.UrlToId[url]
		if !ok {
			continue
		}

		err = os.Remove(filepath.Join(id.downloadDir, imgID+"."+id.registry.content.IdToExt[imgID]))
		if err != nil {
			continue
		}

		delete(id.registry.content.UrlToId, url)
		delete(id.registry.content.IdToUrl, imgID)
		delete(id.registry.content.IdToExt, imgID)
	}
	return
}

// downloadImage downloads an image from a URL, retrying transient failures.
func (id *ImageDownloader) downloadImage(url string) {
	defer util.HandlePanicInModuleThen("util/image_downloader/downloadImage", func() {})

	if url == "" {
		id.logger.Warn().Msg("image downloader: Empty URL provided, skipping download")
		return
	}

	for attempt := 1; attempt <= imageDownloadMaxAttempts; attempt++ {
		if id.isDownloaded(url) {
			id.logger.Debug().Msgf("image downloader: Image from URL %s has already been downloaded", url)
			return
		}

		err := id.downloadImageOnce(url)
		if err == nil {
			return
		}

		if attempt == imageDownloadMaxAttempts {
			id.logger.Error().Err(err).Msgf("image downloader: Failed to download image from URL %s after %d attempts", url, imageDownloadMaxAttempts)
			return
		}

		id.logger.Warn().Err(err).Msgf("image downloader: Failed to download image from URL %s, retrying (%d/%d)", url, attempt, imageDownloadMaxAttempts)
		select {
		case <-time.After(imageDownloadRetryDelay * time.Duration(attempt)):
		case <-id.cancelChannel:
			return
		}
	}
}

func (id *ImageDownloader) downloadImageOnce(url string) error {
	id.logger.Info().Msgf("image downloader: Downloading image from URL: %s", url)

	resp, err := imageDownloadClient.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("unexpected status %s", resp.Status)
	}

	buf, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	_, _, format, err := util.DetectImageFormatAndDimensions(buf, url)
	if err != nil {
		return err
	}

	imgID := uuid.NewString()
	filePath := filepath.Join(id.downloadDir, imgID+"."+format)
	if err := os.WriteFile(filePath, buf, 0644); err != nil {
		return err
	}

	id.registryMu.Lock()
	id.registry.addUrl(imgID, url, format)
	id.registryMu.Unlock()

	return nil
}

// isDownloaded reports whether the URL is registered and its file still exists.
// Missing files are removed from the registry so they are retried.
func (id *ImageDownloader) isDownloaded(url string) bool {
	id.registryMu.Lock()
	defer id.registryMu.Unlock()

	imgID, ok := id.registry.content.UrlToId[url]
	if !ok {
		return false
	}

	ext := id.registry.content.IdToExt[imgID]
	if ext == "" {
		return false
	}

	info, err := os.Stat(filepath.Join(id.downloadDir, imgID+"."+ext))
	if err == nil && info.Size() > 0 {
		return true
	}

	delete(id.registry.content.UrlToId, url)
	delete(id.registry.content.IdToUrl, imgID)
	delete(id.registry.content.IdToExt, imgID)
	return false
}

//////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

func (r *Registry) setup() (err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	defer util.HandlePanicInModuleThen("util/image_downloader/setup", func() {
		err = fmt.Errorf("image downloader: Failed to setup registry")
	})

	if r.content.IdToUrl != nil && r.content.UrlToId != nil {
		return nil
	}

	r.content.UrlToId = make(map[string]string)
	r.content.IdToUrl = make(map[string]string)
	r.content.IdToExt = make(map[string]string)

	// Check if the registry exists
	_ = os.MkdirAll(filepath.Dir(r.registryPath), os.ModePerm)
	_, err = os.Stat(r.registryPath)
	if os.IsNotExist(err) {
		// Create the registry file
		err = os.WriteFile(r.registryPath, []byte("{}"), os.ModePerm)
		if err != nil {
			return err
		}
	}

	// Read the registry file
	file, err := os.Open(r.registryPath)
	if err != nil {
		return err
	}
	defer file.Close()

	// Decode the registry file if there is content
	if file != nil {
		r.logger.Debug().Msg("image downloader: Reading registry content")
		err = json.NewDecoder(file).Decode(&r.content)
		if err != nil {
			return err
		}
	}

	if r.content == nil {
		r.content = &RegistryContent{}
	}
	if r.content.UrlToId == nil {
		r.content.UrlToId = make(map[string]string)
	}
	if r.content.IdToUrl == nil {
		r.content.IdToUrl = make(map[string]string)
	}
	if r.content.IdToExt == nil {
		r.content.IdToExt = make(map[string]string)
	}

	return nil
}

// save verifies and saves the registry content.
func (r *Registry) save(urls []string) (err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	defer util.HandlePanicInModuleThen("util/image_downloader/save", func() {
		err = fmt.Errorf("image downloader: Failed to save registry content")
	})

	missing := 0
	for _, url := range urls {
		if url == "" {
			continue
		}
		if _, ok := r.content.UrlToId[url]; !ok {
			missing++
		}
	}

	data, err := json.Marshal(r.content)
	if err != nil {
		r.logger.Error().Err(err).Msg("image downloader: Failed to marshal registry content")
		return err
	}
	// Persist successful downloads so only failed images are retried next time.
	if err := os.WriteFile(r.registryPath, data, 0644); err != nil {
		r.logger.Error().Err(err).Msg("image downloader: Failed to write registry content")
		return err
	}

	if missing > 0 {
		return fmt.Errorf("image downloader: %d image(s) could not be downloaded", missing)
	}

	return nil
}

func (r *Registry) addUrl(imgID, url, format string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.content.UrlToId[url] = imgID
	r.content.IdToUrl[imgID] = url
	r.content.IdToExt[imgID] = format
}
