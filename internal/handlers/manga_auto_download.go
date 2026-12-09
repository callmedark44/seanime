package handlers

import (
	"errors"
	"strconv"

	"github.com/labstack/echo/v4"
)

// HandleGetMangaAutoDownloadEntries
//
//	@summary returns the manga monitored for automatic chapter downloads.
//	@route /api/v1/manga/auto-download [GET]
//	@returns []int
func (h *Handler) HandleGetMangaAutoDownloadEntries(c echo.Context) error {
	entries, err := h.App.Database.GetMangaAutoDownloadEntries()
	if err != nil {
		return h.RespondWithError(c, err)
	}

	ids := make([]int, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.MediaID)
	}

	return h.RespondWithData(c, ids)
}

// HandleAddMangaAutoDownloadEntry
//
//	@summary monitors a manga for automatic chapter downloads.
//	@route /api/v1/manga/auto-download [POST]
//	@returns bool
func (h *Handler) HandleAddMangaAutoDownloadEntry(c echo.Context) error {
	type body struct {
		MediaId int `json:"mediaId"`
	}
	var b body
	if err := c.Bind(&b); err != nil {
		return h.RespondWithError(c, err)
	}
	if b.MediaId <= 0 {
		return h.RespondWithError(c, errors.New("invalid media id"))
	}

	if err := h.App.Database.AddMangaAutoDownloadEntry(b.MediaId); err != nil {
		return h.RespondWithError(c, err)
	}

	return h.RespondWithData(c, true)
}

// HandleDeleteMangaAutoDownloadEntry
//
//	@summary stops monitoring a manga for automatic chapter downloads.
//	@route /api/v1/manga/auto-download/:mediaId [DELETE]
//	@returns bool
func (h *Handler) HandleDeleteMangaAutoDownloadEntry(c echo.Context) error {
	mediaId, err := strconv.Atoi(c.Param("mediaId"))
	if err != nil || mediaId <= 0 {
		return h.RespondWithError(c, errors.New("invalid media id"))
	}

	if err := h.App.Database.DeleteMangaAutoDownloadEntry(mediaId); err != nil {
		return h.RespondWithError(c, err)
	}

	return h.RespondWithData(c, true)
}
