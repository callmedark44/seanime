package handlers

import (
	"archive/zip"
	"context"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"seanime/internal/api/anilist"
	"seanime/internal/core"
	"seanime/internal/events"
	"seanime/internal/manga"
	chapter_downloader "seanime/internal/manga/downloader"
	seanimeutil "seanime/internal/util"
	"seanime/internal/util/limiter"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
)

// ensureMangaInPlanning adds the manga to the user's AniList list as Planning when it is missing.
func (h *Handler) ensureMangaInPlanning(ctx context.Context, mediaId int) {
	if h.App.AnilistPlatformRef == nil || h.App.AnilistPlatformRef.Get() == nil {
		return
	}
	if collection, err := h.App.GetMangaCollection(false); err == nil && collection != nil {
		if _, found := collection.GetListEntryFromMangaId(mediaId); found {
			return
		}
	}
	client := h.App.AnilistPlatformRef.Get().GetAnilistClient()
	if client == nil {
		return
	}
	rateLimiter := limiter.NewAnilistLimiter()
	rateLimiter.Wait()
	status := anilist.MediaListStatusPlanning
	scoreRaw := 0
	progress := 0
	if _, err := client.UpdateMediaListEntry(ctx, &mediaId, &status, &scoreRaw, &progress, nil, nil); err != nil {
		h.App.Logger.Warn().Err(err).Int("mediaId", mediaId).Msg("manga: Failed to add manga to Planning")
		return
	}
	h.App.Logger.Debug().Int("mediaId", mediaId).Msg("manga: Added manga to Planning")
	_, _ = h.App.RefreshMangaCollection()
}

// splitChapterArchivePath splits "Title/1.cbz/01.jxl" into "Title/1.cbz" and "01.jxl".
func splitChapterArchivePath(p string) (archiveRel string, entryName string, ok bool) {
	lower := strings.ToLower(p)
	idx := strings.Index(lower, chapter_downloader.ChapterArchiveExtension+"/")
	if idx < 0 {
		return "", "", false
	}
	boundary := idx + len(chapter_downloader.ChapterArchiveExtension)
	return p[:boundary], p[boundary+1:], true
}

// serveChapterArchiveEntry serves a single entry from a packed chapter archive.
func serveChapterArchiveEntry(c echo.Context, app *core.App, archiveRel string, entryName string) error {
	root, err := os.OpenRoot(app.Config.Manga.DownloadDir)
	if err != nil {
		return echo.ErrNotFound
	}
	defer root.Close()

	archive, err := root.Open(filepath.FromSlash(archiveRel))
	if err != nil {
		return echo.ErrNotFound
	}
	defer archive.Close()

	stat, err := archive.Stat()
	if err != nil {
		return echo.ErrNotFound
	}

	zr, err := zip.NewReader(archive, stat.Size())
	if err != nil {
		return echo.ErrInternalServerError
	}

	if unescaped, err := url.PathUnescape(entryName); err == nil {
		entryName = unescaped
	}

	for _, f := range zr.File {
		if f.Name != entryName {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return echo.ErrInternalServerError
		}
		defer rc.Close()

		if seanimeutil.IsJXLPath(entryName) {
			if seanimeutil.AcceptsJXL(c.Request().Header.Get(echo.HeaderAccept)) {
				return c.Stream(http.StatusOK, "image/jxl", rc)
			}
			data, contentType, err := seanimeutil.TranscodeJXL(rc)
			if err != nil {
				return echo.ErrInternalServerError
			}
			return c.Blob(http.StatusOK, contentType, data)
		}

		contentType := mime.TypeByExtension(filepath.Ext(entryName))
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		return c.Stream(http.StatusOK, contentType, rc)
	}

	return echo.ErrNotFound
}

// HandleDownloadMangaChapters
//
//	@summary adds chapters to the download queue.
//	@route /api/v1/manga/download-chapters [POST]
//	@returns bool
func (h *Handler) HandleDownloadMangaChapters(c echo.Context) error {

	type body struct {
		MediaId    int      `json:"mediaId"`
		Provider   string   `json:"provider"`
		ChapterIds []string `json:"chapterIds"`
		StartNow   bool     `json:"startNow"`
	}

	var b body
	if err := c.Bind(&b); err != nil {
		return h.RespondWithError(c, err)
	}

	h.App.WSEventManager.SendEvent(events.InfoToast, "Adding chapters to download queue...")

	// Keep the user's AniList list in sync: downloaded manga are added as Planning.
	h.ensureMangaInPlanning(c.Request().Context(), b.MediaId)

	// Resolve the manga title so downloads can be grouped under a named folder.
	title := ""
	if collection, err := h.App.GetMangaCollection(false); err == nil {
		if entry, ok := collection.GetListEntryFromMangaId(b.MediaId); ok && entry.GetMedia() != nil {
			title = entry.GetMedia().GetPreferredTitle()
		}
	}

	// Add chapters to the download queue
	for _, chapterId := range b.ChapterIds {
		err := h.App.MangaDownloader.DownloadChapter(manga.DownloadChapterOptions{
			Provider:  b.Provider,
			MediaId:   b.MediaId,
			ChapterId: chapterId,
			Title:     title,
			StartNow:  b.StartNow,
		})
		if err != nil {
			return h.RespondWithError(c, err)
		}
		time.Sleep(400 * time.Millisecond) // Sleep to avoid rate limiting
	}

	return h.RespondWithData(c, true)
}

// HandleGetMangaDownloadData
//
//	@summary returns the download data for a specific media.
//	@desc This is used to display information about the downloaded and queued chapters in the UI.
//	@desc If the 'cached' parameter is false, it will refresh the data by rescanning the download folder.
//	@route /api/v1/manga/download-data [POST]
//	@returns manga.MediaDownloadData
func (h *Handler) HandleGetMangaDownloadData(c echo.Context) error {

	type body struct {
		MediaId int  `json:"mediaId"`
		Cached  bool `json:"cached"` // If false, it will refresh the data
	}

	var b body
	if err := c.Bind(&b); err != nil {
		return h.RespondWithError(c, err)
	}

	data, err := h.App.MangaDownloader.GetMediaDownloads(b.MediaId, b.Cached)
	if err != nil {
		return h.RespondWithError(c, err)
	}

	return h.RespondWithData(c, data)
}

// HandleGetMangaDownloadQueue
//
//	@summary returns the items in the download queue.
//	@route /api/v1/manga/download-queue [GET]
//	@returns []models.ChapterDownloadQueueItem
func (h *Handler) HandleGetMangaDownloadQueue(c echo.Context) error {

	data, err := h.App.Database.GetChapterDownloadQueue()
	if err != nil {
		return h.RespondWithError(c, err)
	}

	return h.RespondWithData(c, data)
}

// HandleStartMangaDownloadQueue
//
//	@summary starts the download queue if it's not already running.
//	@desc This will start the download queue if it's not already running.
//	@desc Returns 'true' whether the queue was started or not.
//	@route /api/v1/manga/download-queue/start [POST]
//	@returns bool
func (h *Handler) HandleStartMangaDownloadQueue(c echo.Context) error {

	h.App.MangaDownloader.RunChapterDownloadQueue()

	return h.RespondWithData(c, true)
}

// HandleStopMangaDownloadQueue
//
//	@summary stops the manga download queue.
//	@desc This will stop the manga download queue.
//	@desc Returns 'true' whether the queue was stopped or not.
//	@route /api/v1/manga/download-queue/stop [POST]
//	@returns bool
func (h *Handler) HandleStopMangaDownloadQueue(c echo.Context) error {

	h.App.MangaDownloader.StopChapterDownloadQueue()

	return h.RespondWithData(c, true)

}

// HandleClearAllChapterDownloadQueue
//
//	@summary clears all chapters from the download queue.
//	@desc This will clear all chapters from the download queue.
//	@desc Returns 'true' whether the queue was cleared or not.
//	@desc This will also send a websocket event telling the client to refetch the download queue.
//	@route /api/v1/manga/download-queue [DELETE]
//	@returns bool
func (h *Handler) HandleClearAllChapterDownloadQueue(c echo.Context) error {

	err := h.App.Database.ClearAllChapterDownloadQueueItems()
	if err != nil {
		return h.RespondWithError(c, err)
	}

	h.App.WSEventManager.SendEvent(events.ChapterDownloadQueueUpdated, nil)

	return h.RespondWithData(c, true)
}

// HandleResetErroredChapterDownloadQueue
//
//	@summary resets the errored chapters in the download queue.
//	@desc This will reset the errored chapters in the download queue, so they can be re-downloaded.
//	@desc Returns 'true' whether the queue was reset or not.
//	@desc This will also send a websocket event telling the client to refetch the download queue.
//	@route /api/v1/manga/download-queue/reset-errored [POST]
//	@returns bool
func (h *Handler) HandleResetErroredChapterDownloadQueue(c echo.Context) error {

	err := h.App.Database.ResetErroredChapterDownloadQueueItems()
	if err != nil {
		return h.RespondWithError(c, err)
	}

	h.App.WSEventManager.SendEvent(events.ChapterDownloadQueueUpdated, nil)

	return h.RespondWithData(c, true)
}

// HandleDeleteMangaDownloadedChapters
//
//	@summary deletes downloaded chapters.
//	@desc This will delete downloaded chapters from the filesystem.
//	@desc Returns 'true' whether the chapters were deleted or not.
//	@desc The client should refetch the download data after this.
//	@route /api/v1/manga/download-chapter [DELETE]
//	@returns bool
func (h *Handler) HandleDeleteMangaDownloadedChapters(c echo.Context) error {

	type body struct {
		DownloadIds []chapter_downloader.DownloadID `json:"downloadIds"`
	}

	var b body
	if err := c.Bind(&b); err != nil {
		return h.RespondWithError(c, err)
	}

	err := h.App.MangaDownloader.DeleteChapters(b.DownloadIds)
	if err != nil {
		return h.RespondWithError(c, err)
	}

	return h.RespondWithData(c, true)
}

// HandleGetMangaDownloadsList
//
//	@summary displays the list of downloaded manga.
//	@desc This analyzes the download folder and returns a well-formatted structure for displaying downloaded manga.
//	@desc It returns a list of manga.DownloadListItem where the media data might be nil if it's not in the AniList collection.
//	@route /api/v1/manga/downloads [GET]
//	@returns []manga.DownloadListItem
func (h *Handler) HandleGetMangaDownloadsList(c echo.Context) error {

	mangaCollection, err := h.App.GetMangaCollection(false)
	if err != nil {
		return h.RespondWithError(c, err)
	}

	res, err := h.App.MangaDownloader.NewDownloadList(&manga.NewDownloadListOptions{
		MangaCollection: mangaCollection,
	})
	if err != nil {
		return h.RespondWithError(c, err)
	}

	return h.RespondWithData(c, res)
}
