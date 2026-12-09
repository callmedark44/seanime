package handlers

import (
	"bytes"
	"encoding/xml"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"seanime/internal/extension"
	manga_providers "seanime/internal/manga/providers"
	"seanime/internal/util"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
)

const opdsContentType = "application/atom+xml;profile=opds-catalog;kind=%s"

// HandleOPDSRoot
//
//	@summary returns the OPDS root navigation feed.
//	@route /api/v1/opds [GET]
func (h *Handler) HandleOPDSRoot(c echo.Context) error {
	base := h.opdsBaseURL(c)
	updated := time.Now().UTC().Format(time.RFC3339)

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	b.WriteString(`<feed xmlns="http://www.w3.org/2005/Atom" xmlns:opds="http://opds-spec.org/2010/catalog" xmlns:pse="http://vaemendis.net/opds-pse/ns">`)
	opdsWriteHeader(&b, "urn:seanime:opds", "Seanime", updated)
	opdsWriteLink(&b, "self", base+"/api/v1/opds", opdsContentType, "navigation")
	opdsWriteEntryStart(&b, "urn:seanime:opds:downloads", "Downloaded manga", updated)
	b.WriteString(`<content type="text">Manga chapters available locally on this server</content>`)
	opdsWriteLink(&b, "subsection", base+"/api/v1/opds/downloads", opdsContentType, "navigation")
	b.WriteString(`</entry>`)
	b.WriteString(`</feed>`)

	return c.Blob(http.StatusOK, "application/atom+xml;profile=opds-catalog;kind=navigation", []byte(b.String()))
}

// HandleOPDSDownloads
//
//	@summary returns the OPDS list of manga with downloaded chapters.
//	@route /api/v1/opds/downloads [GET]
func (h *Handler) HandleOPDSDownloads(c echo.Context) error {
	collection, err := h.App.GetMangaCollection(false)
	if err != nil {
		return h.RespondWithError(c, err)
	}

	containers, err := h.App.MangaRepository.GetDownloadedChapterContainers(collection)
	if err != nil {
		return h.RespondWithError(c, err)
	}

	base := h.opdsBaseURL(c)
	updated := time.Now().UTC().Format(time.RFC3339)

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	b.WriteString(`<feed xmlns="http://www.w3.org/2005/Atom" xmlns:opds="http://opds-spec.org/2010/catalog" xmlns:pse="http://vaemendis.net/opds-pse/ns">`)
	opdsWriteHeader(&b, "urn:seanime:opds:downloads", "Seanime - Downloaded manga", updated)
	opdsWriteLink(&b, "self", base+"/api/v1/opds/downloads", opdsContentType, "navigation")
	opdsWriteLink(&b, "start", base+"/api/v1/opds", opdsContentType, "navigation")

	for _, container := range containers {
		if container == nil || len(container.Chapters) == 0 {
			continue
		}
		title := strconv.Itoa(container.MediaId)
		if entry, ok := collection.GetListEntryFromMangaId(container.MediaId); ok {
			if media := entry.GetMedia(); media != nil {
				title = media.GetPreferredTitle()
			}
		}
		opdsWriteEntryStart(&b, "urn:seanime:manga:"+strconv.Itoa(container.MediaId), title, updated)
		b.WriteString(`<content type="text">` + opdsEscape(strconv.Itoa(len(container.Chapters))+" chapter(s)") + `</content>`)
		opdsWriteLink(&b, "subsection", base+"/api/v1/opds/media/"+strconv.Itoa(container.MediaId), opdsContentType, "acquisition")
		b.WriteString(`</entry>`)
	}

	b.WriteString(`</feed>`)
	return c.Blob(http.StatusOK, "application/atom+xml;profile=opds-catalog;kind=navigation", []byte(b.String()))
}

// HandleOPDSMedia
//
//	@summary returns the OPDS acquisition feed for a manga.
//	@route /api/v1/opds/media/{id} [GET]
func (h *Handler) HandleOPDSMedia(c echo.Context) error {
	mediaId, err := strconv.Atoi(c.Param("id"))
	if err != nil || mediaId <= 0 {
		return h.RespondWithStatusError(c, http.StatusBadRequest, errors.New("invalid media id"))
	}

	collection, err := h.App.GetMangaCollection(false)
	if err != nil {
		return h.RespondWithError(c, err)
	}

	containers, err := h.App.MangaRepository.GetDownloadedMangaChapterContainers(mediaId, collection)
	if err != nil {
		return h.RespondWithError(c, err)
	}

	title := strconv.Itoa(mediaId)
	if entry, ok := collection.GetListEntryFromMangaId(mediaId); ok {
		if media := entry.GetMedia(); media != nil {
			title = media.GetPreferredTitle()
		}
	}

	base := h.opdsBaseURL(c)
	updated := time.Now().UTC().Format(time.RFC3339)

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	b.WriteString(`<feed xmlns="http://www.w3.org/2005/Atom" xmlns:opds="http://opds-spec.org/2010/catalog" xmlns:pse="http://vaemendis.net/opds-pse/ns">`)
	opdsWriteHeader(&b, "urn:seanime:manga:"+strconv.Itoa(mediaId), title, updated)
	opdsWriteLink(&b, "self", base+"/api/v1/opds/media/"+strconv.Itoa(mediaId), opdsContentType, "acquisition")
	opdsWriteLink(&b, "start", base+"/api/v1/opds", opdsContentType, "navigation")
	opdsWriteLink(&b, "up", base+"/api/v1/opds/downloads", opdsContentType, "navigation")

	for _, container := range containers {
		if container == nil {
			continue
		}
		for _, chapter := range container.Chapters {
			if chapter == nil {
				continue
			}
			pageContainer, err := h.App.MangaRepository.GetMangaPageContainer(container.Provider, container.MediaId, chapter.ID, false, h.App.IsOfflineRef())
			if err != nil || pageContainer == nil || len(pageContainer.Pages) == 0 {
				continue
			}

			query := url.Values{}
			query.Set("provider", container.Provider)
			query.Set("mediaId", strconv.Itoa(container.MediaId))
			query.Set("chapterId", chapter.ID)
			pageTemplate := base + "/api/v1/opds/page?" + query.Encode() + "&page={pageNumber}"
			firstPage := base + "/api/v1/opds/page?" + query.Encode() + "&page=0"

			opdsWriteEntryStart(&b, "urn:seanime:manga:"+strconv.Itoa(container.MediaId)+":chapter:"+chapter.ID, chapter.Title, updated)
			b.WriteString(`<author><name>` + opdsEscape(container.Provider) + `</name></author>`)
			b.WriteString(`<content type="text">` + opdsEscape(strconv.Itoa(len(pageContainer.Pages))+" page(s)") + `</content>`)
			opdsWriteLink(&b, "http://opds-spec.org/image", firstPage, "image/jpeg", "")
			b.WriteString(`<link rel="http://opds-spec.org/acquisition" href="` + opdsEscape(pageTemplate) + `" type="image/jpeg" pse:count="` + strconv.Itoa(len(pageContainer.Pages)) + `"/>`)
			b.WriteString(`</entry>`)
		}
	}

	b.WriteString(`</feed>`)
	return c.Blob(http.StatusOK, "application/atom+xml;profile=opds-catalog;kind=acquisition", []byte(b.String()))
}

// HandleOPDSPage
//
//	@summary returns a single manga page for OPDS-PSE readers.
//	@route /api/v1/opds/page [GET]
func (h *Handler) HandleOPDSPage(c echo.Context) error {
	mediaId, err := strconv.Atoi(c.QueryParam("mediaId"))
	if err != nil || mediaId <= 0 {
		return h.RespondWithStatusError(c, http.StatusBadRequest, errors.New("invalid media id"))
	}

	provider := c.QueryParam("provider")
	chapterId := c.QueryParam("chapterId")
	if provider == "" || chapterId == "" {
		return h.RespondWithStatusError(c, http.StatusBadRequest, errors.New("missing chapter"))
	}

	pageIndex := 0
	if page := c.QueryParam("page"); page != "" && page != "{pageNumber}" {
		pageIndex, err = strconv.Atoi(page)
		if err != nil || pageIndex < 0 {
			return h.RespondWithStatusError(c, http.StatusBadRequest, errors.New("invalid page"))
		}
	}

	if provider == manga_providers.LocalProvider {
		pageContainer, err := h.App.MangaRepository.GetMangaPageContainer(provider, mediaId, chapterId, false, h.App.IsOfflineRef())
		if err != nil {
			return h.RespondWithError(c, err)
		}
		if pageIndex >= len(pageContainer.Pages) {
			return h.RespondWithStatusError(c, http.StatusNotFound, errors.New("page not found"))
		}

		providerExtension, ok := extension.GetExtension[extension.MangaProviderExtension](h.App.ExtensionRepository.GetExtensionBank(), manga_providers.LocalProvider)
		if !ok {
			return h.RespondWithError(c, errors.New("manga: Local provider not found"))
		}
		localProvider, ok := providerExtension.GetProvider().(*manga_providers.Local)
		if !ok {
			return h.RespondWithError(c, errors.New("manga: Local provider not found"))
		}

		page := pageContainer.Pages[pageIndex]
		reader, err := localProvider.ReadPage(strings.TrimPrefix(page.URL, manga_providers.LocalServePath))
		if err != nil {
			return h.RespondWithError(c, err)
		}
		defer reader.Close()

		if util.IsJXLPath(page.URL) {
			if util.AcceptsJXL(c.Request().Header.Get(echo.HeaderAccept)) {
				return c.Stream(http.StatusOK, "image/jxl", reader)
			}
			data, contentType, err := util.TranscodeJXL(reader)
			if err != nil {
				return h.RespondWithError(c, err)
			}
			return c.Blob(http.StatusOK, contentType, data)
		}

		return c.Stream(http.StatusOK, opdsPageContentType(page.URL), reader)
	}

	reader, pagePath, err := h.App.MangaRepository.GetDownloadedMangaPageReader(provider, mediaId, chapterId, pageIndex)
	if err != nil {
		return h.RespondWithError(c, err)
	}
	defer reader.Close()

	if util.IsJXLPath(pagePath) {
		if util.AcceptsJXL(c.Request().Header.Get(echo.HeaderAccept)) {
			return c.Stream(http.StatusOK, "image/jxl", reader)
		}
		data, contentType, err := util.TranscodeJXL(reader)
		if err != nil {
			return h.RespondWithError(c, err)
		}
		return c.Blob(http.StatusOK, contentType, data)
	}

	return c.Stream(http.StatusOK, opdsPageContentType(pagePath), reader)
}

func (h *Handler) opdsBaseURL(c echo.Context) string {
	view := createRequestBoundaryView(c.Request())
	host := view.host
	if host == "" {
		host = c.Request().Host
	}
	scheme := view.scheme
	if scheme == "" {
		scheme = c.Scheme()
	}
	basePath := ""
	if h != nil && h.App != nil && h.App.Config != nil {
		basePath = h.App.Config.Server.BasePath
	}
	return scheme + "://" + host + basePath
}

func opdsWriteHeader(b *strings.Builder, id, title, updated string) {
	b.WriteString(`<id>` + opdsEscape(id) + `</id>`)
	b.WriteString(`<title>` + opdsEscape(title) + `</title>`)
	b.WriteString(`<updated>` + opdsEscape(updated) + `</updated>`)
	b.WriteString(`<author><name>Seanime</name></author>`)
}

func opdsWriteLink(b *strings.Builder, rel, href, contentType, kind string) {
	b.WriteString(`<link rel="` + opdsEscape(rel) + `" href="` + opdsEscape(href) + `"`)
	if contentType != "" {
		if strings.Contains(contentType, "%s") {
			contentType = strings.Replace(contentType, "%s", kind, 1)
		}
		b.WriteString(` type="` + opdsEscape(contentType) + `"`)
	}
	b.WriteString(`/>`)
}

func opdsWriteEntryStart(b *strings.Builder, id, title, updated string) {
	b.WriteString(`<entry>`)
	opdsWriteHeader(b, id, title, updated)
}

func opdsEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func opdsPageContentType(path string) string {
	if contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(path))); contentType != "" {
		return contentType
	}
	return "image/jpeg"
}
