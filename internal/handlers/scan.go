package handlers

import (
	"context"
	"errors"
	"fmt"
	"seanime/internal/api/anilist"
	"seanime/internal/database/db_bridge"
	"seanime/internal/library/anime"
	"seanime/internal/library/autoscanner"
	"seanime/internal/library/scanner"
	"seanime/internal/library/summary"
	"seanime/internal/notifier"
	"seanime/internal/util/limiter"

	"github.com/labstack/echo/v4"
)

// HandleScanLocalFiles
//
//	@summary scans the user's library.
//	@desc This will scan the user's library.
//	@desc The response is ignored, the client should re-fetch the library after this.
//	@route /api/v1/library/scan [POST]
//	@returns []anime.LocalFile
func (h *Handler) HandleScanLocalFiles(c echo.Context) error {
	if err := h.guardStrictLocalOnlyAction(c); err != nil {
		return err
	}

	type body struct {
		Enhanced                   bool `json:"enhanced"`
		EnhanceWithOfflineDatabase bool `json:"enhanceWithOfflineDatabase"`
		SkipLockedFiles            bool `json:"skipLockedFiles"`
		SkipIgnoredFiles           bool `json:"skipIgnoredFiles"`
	}

	var b body
	if err := c.Bind(&b); err != nil {
		return h.RespondWithError(c, err)
	}

	// Retrieve the user's library path
	libraryPath, err := h.App.Database.GetLibraryPathFromSettings()
	if err != nil {
		return h.RespondWithError(c, err)
	}
	additionalLibraryPaths, err := h.App.Database.GetAdditionalLibraryPathsFromSettings()
	if err != nil {
		return h.RespondWithError(c, err)
	}

	// Refuse to scan when a library path is unavailable (unmounted drive, typo),
	// otherwise the saved library would silently lose that path's entries
	if !autoscanner.CanPersistEmptyLibrary(h.App.Settings.GetLibrary()) {
		return h.RespondWithError(c, errors.New("one or more library paths are unavailable; scan cancelled"))
	}

	// Get the latest local files
	existingLfs, _, err := db_bridge.GetLocalFiles(h.App.Database)
	if err != nil {
		return h.RespondWithError(c, err)
	}

	// Get the latest shelved local files
	existingShelvedLfs, err := db_bridge.GetShelvedLocalFiles(h.App.Database)
	if err != nil {
		return h.RespondWithError(c, err)
	}

	// +---------------------+
	// |       Scanner       |
	// +---------------------+

	// Serialize with auto scans so the two cannot overwrite each other's results
	if !scanner.ScanMu.TryLock() {
		return h.RespondWithError(c, errors.New("a library scan is already in progress"))
	}
	defer scanner.ScanMu.Unlock()

	// Create scan summary logger
	scanSummaryLogger := summary.NewScanSummaryLogger()

	// Create a new scan logger
	scanLogger, err := scanner.NewScanLogger(h.App.Config.Logs.Dir)
	if err != nil {
		return h.RespondWithError(c, err)
	}
	defer scanLogger.Done()

	ac, _ := h.App.GetAnimeCollection(false)

	// Create a new scanner
	sc := scanner.Scanner{
		DirPath:                    libraryPath,
		OtherDirPaths:              additionalLibraryPaths,
		Enhanced:                   b.Enhanced,
		EnhanceWithOfflineDatabase: b.EnhanceWithOfflineDatabase,
		PlatformRef:                h.App.AnilistPlatformRef,
		Logger:                     h.App.Logger,
		WSEventManager:             h.App.WSEventManager,
		ExistingLocalFiles:         existingLfs,
		SkipLockedFiles:            b.SkipLockedFiles,
		SkipIgnoredFiles:           b.SkipIgnoredFiles,
		ScanSummaryLogger:          scanSummaryLogger,
		ScanLogger:                 scanLogger,
		MetadataProviderRef:        h.App.MetadataProviderRef,
		MatchingAlgorithm:          h.App.Settings.GetLibrary().ScannerMatchingAlgorithm,
		MatchingThreshold:          h.App.Settings.GetLibrary().ScannerMatchingThreshold,
		UseLegacyMatching:          h.App.Settings.GetLibrary().ScannerUseLegacyMatching,
		WithShelving:               true,
		ExistingShelvedFiles:       existingShelvedLfs,
		ConfigAsString:             h.App.Settings.GetLibrary().ScannerConfig,
		AnimeCollection:            ac,
	}

	// Scan the library
	allLfs, err := sc.Scan(c.Request().Context())
	if err != nil {
		if errors.Is(err, scanner.ErrNoLocalFiles) {
			return h.RespondWithData(c, []interface{}{})
		}

		return h.RespondWithError(c, err)
	}

	// Insert the local files
	lfs, err := db_bridge.InsertLocalFiles(h.App.Database, allLfs)
	if err != nil {
		return h.RespondWithError(c, err)
	}

	unmatchedCount := 0
	for _, lf := range lfs {
		if lf.MediaId == 0 && !lf.Ignored {
			unmatchedCount++
		}
	}
	if unmatchedCount > 0 {
		notifier.GlobalNotifier.Notify(notifier.AutoScanner, fmt.Sprintf("%d file(s) could not be matched. Use \"Resolve unmatched\" in Seanime to review them.", unmatchedCount))
	}

	// Add media matched during the scan to the user's AniList list as Planning
	// if they are not in it yet (e.g. sequels/spin-offs found by enhanced scanning).
	h.addMatchedMediaToPlanning(c.Request().Context(), ac, lfs)

	// Save the shelved local files
	err = db_bridge.SaveShelvedLocalFiles(h.App.Database, sc.GetShelvedLocalFiles())
	if err != nil {
		return h.RespondWithError(c, err)
	}

	// Save the scan summary
	_ = db_bridge.InsertScanSummary(h.App.Database, scanSummaryLogger.GenerateSummary())

	go h.App.AutoDownloader.CleanUpDownloadedItems()

	go h.App.RefreshAnimeCollection()

	go h.App.UpdateLibrarySize(true)

	return h.RespondWithData(c, lfs)

}

// addMatchedMediaToPlanning adds media matched during a scan to the user's AniList
// list as Planning when they are not in it yet.
func (h *Handler) addMatchedMediaToPlanning(ctx context.Context, collection *anilist.AnimeCollection, lfs []*anime.LocalFile) {
	if h.App.AnilistPlatformRef == nil || h.App.AnilistPlatformRef.Get() == nil {
		return
	}
	client := h.App.AnilistPlatformRef.Get().GetAnilistClient()
	if client == nil {
		return
	}

	missing := make(map[int]struct{})
	for _, lf := range lfs {
		if lf.MediaId <= 0 {
			continue
		}
		if collection != nil {
			if _, found := collection.GetListEntryFromAnimeId(lf.MediaId); found {
				continue
			}
		}
		missing[lf.MediaId] = struct{}{}
	}
	if len(missing) == 0 {
		return
	}

	rateLimiter := limiter.NewAnilistLimiter()
	status := anilist.MediaListStatusPlanning
	scoreRaw := 0
	progress := 0
	for mediaId := range missing {
		rateLimiter.Wait()
		id := mediaId
		if _, err := client.UpdateMediaListEntry(ctx, &id, &status, &scoreRaw, &progress, nil, nil); err != nil {
			h.App.Logger.Warn().Err(err).Int("mediaId", id).Msg("library: failed to add media to Planning")
			continue
		}
		h.App.Logger.Debug().Int("mediaId", id).Msg("library: added matched media to Planning")
	}
}
