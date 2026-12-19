package autoscanner

import (
	"context"
	"errors"
	"fmt"
	"seanime/internal/api/anilist"
	"seanime/internal/api/metadata_provider"
	"seanime/internal/database/db"
	"seanime/internal/database/db_bridge"
	"seanime/internal/database/models"
	"seanime/internal/events"
	"seanime/internal/library/autodownloader"
	"seanime/internal/library/filesystem"
	"seanime/internal/library/scanner"
	"seanime/internal/library/summary"
	"seanime/internal/notifier"
	"seanime/internal/platforms/platform"
	"seanime/internal/util"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"
)

type (
	AutoScanner struct {
		fileActionCh        chan struct{} // Used to notify the scanner that a file action has occurred.
		waiting             bool          // Used to prevent multiple scans from occurring at the same time.
		missedAction        bool          // Used to indicate that a file action was missed while scanning.
		mu                  sync.Mutex
		scannedCh           chan struct{}
		waitTime            time.Duration // Wait time to listen to additional changes before triggering a scan.
		enabled             bool
		settings            models.LibrarySettings
		platformRef         *util.Ref[platform.Platform]
		logger              *zerolog.Logger
		wsEventManager      events.WSEventManagerInterface
		db                  *db.Database                   // Database instance is required to update the local files.
		autoDownloader      *autodownloader.AutoDownloader // AutoDownloader instance is required to refresh queue.
		metadataProviderRef *util.Ref[metadata_provider.Provider]
		logsDir             string
		scanning            atomic.Bool
		onRefreshCollection func()
		animeCollection     *anilist.AnimeCollection
		pendingStartupScan  bool
	}
	NewAutoScannerOptions struct {
		Database            *db.Database
		PlatformRef         *util.Ref[platform.Platform]
		Logger              *zerolog.Logger
		WSEventManager      events.WSEventManagerInterface
		Enabled             bool
		AutoDownloader      *autodownloader.AutoDownloader
		WaitTime            time.Duration
		MetadataProviderRef *util.Ref[metadata_provider.Provider]
		LogsDir             string
		OnRefreshCollection func()
	}
)

func New(opts *NewAutoScannerOptions) *AutoScanner {
	wt := time.Second * 15 // Default wait time is 15 seconds.
	if opts.WaitTime > 0 {
		wt = opts.WaitTime
	}

	return &AutoScanner{
		fileActionCh:        make(chan struct{}, 1),
		waiting:             false,
		missedAction:        false,
		mu:                  sync.Mutex{},
		scannedCh:           make(chan struct{}, 1),
		waitTime:            wt,
		enabled:             opts.Enabled,
		platformRef:         opts.PlatformRef,
		logger:              opts.Logger,
		wsEventManager:      opts.WSEventManager,
		db:                  opts.Database,
		autoDownloader:      opts.AutoDownloader,
		metadataProviderRef: opts.MetadataProviderRef,
		logsDir:             opts.LogsDir,
		onRefreshCollection: opts.OnRefreshCollection,
	}
}

func (as *AutoScanner) SetAnimeCollection(ac *anilist.AnimeCollection) {
	as.mu.Lock()
	as.animeCollection = ac
	pending := as.pendingStartupScan
	as.pendingStartupScan = false
	as.mu.Unlock()

	if pending {
		go as.RunIfChanged()
	}
}

func (as *AutoScanner) getAnimeCollection() *anilist.AnimeCollection {
	as.mu.Lock()
	defer as.mu.Unlock()
	return as.animeCollection
}

// Notify is used to notify the AutoScanner that a file action has occurred.
func (as *AutoScanner) Notify() {
	if as == nil {
		return
	}

	defer util.HandlePanicInModuleThen("scanner/autoscanner/Notify", func() {
		as.logger.Error().Msg("autoscanner: recovered from panic")
	})

	as.mu.Lock()
	defer as.mu.Unlock()

	// If we are currently scanning, we will set the missedAction flag to true.
	if as.waiting {
		as.missedAction = true
		return
	}

	if as.enabled {
		select {
		case as.fileActionCh <- struct{}{}:
		default:
			// A signal is already pending; the consumer coalesces them anyway.
		}
	}
}

// Start starts the AutoScanner in a goroutine.
func (as *AutoScanner) Start() {
	go func() {
		if as.enabled {
			as.logger.Info().Msg("autoscanner: Module started")
		}

		as.watch()
	}()
}

// SetSettings should be called after the settings are fetched and updated from the database.
func (as *AutoScanner) SetSettings(settings models.LibrarySettings) {
	as.mu.Lock()
	defer as.mu.Unlock()

	as.enabled = settings.AutoScan
	as.settings = settings
}

func (as *AutoScanner) IsEnabled() bool {
	if as == nil {
		return false
	}

	as.mu.Lock()
	defer as.mu.Unlock()

	return as.enabled
}

func (as *AutoScanner) IsWaiting() bool {
	if as == nil {
		return false
	}

	as.mu.Lock()
	defer as.mu.Unlock()

	return as.waiting
}

func (as *AutoScanner) IsScanning() bool {
	if as == nil {
		return false
	}

	return as.scanning.Load()
}

func (as *AutoScanner) GetWaitTime() time.Duration {
	if as == nil {
		return 0
	}

	return as.waitTime
}

// watch is used to watch for file actions and trigger a scan.
// When a file action occurs, it will wait 30 seconds before triggering a scan.
// If another file action occurs within that 30 seconds, it will reset the timer.
// After the 30 seconds have passed, it will trigger a scan.
// When a scan is complete, it will check the missedAction flag and trigger another scan if necessary.
func (as *AutoScanner) watch() {
	defer util.HandlePanicInModuleThen("scanner/autoscanner/watch", func() {
		as.logger.Error().Msg("autoscanner: recovered from panic")
	})

	for {
		// Block until the file action channel is ready to receive a signal.
		<-as.fileActionCh
		as.waitAndScan()
	}

}

// waitAndScan is used to wait for additional file actions before triggering a scan.
func (as *AutoScanner) waitAndScan() {
	as.logger.Trace().Msgf("autoscanner: File action occurred, waiting %v seconds before triggering a scan.", as.waitTime.Seconds())
	as.mu.Lock()
	as.waiting = true       // Set the scanning flag to true.
	as.missedAction = false // Reset the missedAction flag.
	as.mu.Unlock()

	// Wait 30 seconds before triggering a scan.
	// During this time, if another file action occurs, it will reset the timer after it has expired.
	<-time.After(as.waitTime)

	as.mu.Lock()
	// If a file action occurred while we were waiting, wait again.
	if as.missedAction {
		as.logger.Trace().Msg("autoscanner: Missed file action")
		as.mu.Unlock()
		as.waitAndScan()
		return
	}

	as.waiting = false
	as.mu.Unlock()

	// Trigger a scan.
	as.scan()
}

// RunNow bypasses checks and triggers a scan immediately, even if the autoscanner is disabled.
func (as *AutoScanner) RunNow() {
	as.scan()
}

// RunIfChanged triggers a scan only when the files on disk differ from the stored local files.
func (as *AutoScanner) RunIfChanged() {
	changed, err := as.hasLibraryChanged()
	if err != nil {
		as.logger.Error().Err(err).Msg("autoscanner: Failed to check for library changes")
		return
	}
	if !changed {
		as.logger.Debug().Msg("autoscanner: No library changes detected")
		return
	}

	as.mu.Lock()
	if as.animeCollection == nil {
		as.pendingStartupScan = true
		as.mu.Unlock()
		as.logger.Debug().Msg("autoscanner: Waiting for AniList collection before scanning")
		return
	}
	as.mu.Unlock()

	as.scan()
}

func (as *AutoScanner) hasLibraryChanged() (bool, error) {
	if as == nil || as.db == nil {
		return false, nil
	}

	settings, err := as.db.GetSettings()
	if err != nil {
		return false, err
	}
	if settings == nil || settings.Library == nil {
		return false, nil
	}

	existingLfs, _, err := db_bridge.GetLocalFiles(as.db)
	if err != nil {
		return false, err
	}

	existing := make(map[string]struct{}, len(existingLfs))
	for _, lf := range existingLfs {
		existing[lf.GetNormalizedPath()] = struct{}{}
	}

	disk := make(map[string]struct{})
	for _, path := range settings.Library.GetLibraryPaths() {
		if path == "" {
			continue
		}
		paths, err := filesystem.GetMediaFilePathsFromDirS(path)
		if err != nil {
			return false, err
		}
		for _, p := range paths {
			disk[util.NormalizePath(p)] = struct{}{}
		}
	}

	if len(existing) != len(disk) {
		return true, nil
	}
	for path := range disk {
		if _, ok := existing[path]; !ok {
			return true, nil
		}
	}

	// Files changed only in the database (e.g. unmatched by the user) must
	// also trigger a scan so enhanced matching retries them on launch.
	for _, lf := range existingLfs {
		if lf.MediaId == 0 {
			return true, nil
		}
	}

	return false, nil
}

// scan is used to trigger a scan.
func (as *AutoScanner) scan() {
	defer util.HandlePanicInModuleThen("scanner/autoscanner/scan", func() {
		as.logger.Error().Msg("autoscanner: Recovered from panic")
	})

	// Guard: prevent concurrent scans
	if !as.scanning.CompareAndSwap(false, true) {
		as.logger.Warn().Msg("autoscanner: Scan already in progress, skipping")
		return
	}
	defer as.scanning.Store(false)

	// Serialize with manual scans too. Skip instead of waiting: an auto scan
	// must never block on (or deadlock with) a user-triggered one.
	if !scanner.ScanMu.TryLock() {
		as.logger.Debug().Msg("autoscanner: Another scan is in progress, skipping")
		return
	}
	defer scanner.ScanMu.Unlock()

	// Create scan summary logger
	scanSummaryLogger := summary.NewScanSummaryLogger()

	as.logger.Trace().Msg("autoscanner: Starting scanner")
	as.wsEventManager.SendEvent(events.AutoScanStarted, nil)
	unmatchedCount := 0
	defer func() {
		as.wsEventManager.SendEvent(events.AutoScanCompleted, unmatchedCount)
	}()

	settings, err := as.db.GetSettings()
	if err != nil || settings == nil {
		as.logger.Error().Err(err).Msg("autoscanner: Failed to get settings")
		return
	}
	if settings.Library == nil {
		as.logger.Error().Msg("autoscanner: Library settings are not set")
		return
	}

	if settings.Library.LibraryPath == "" {
		as.logger.Error().Msg("autoscanner: Library path is not set")
		return
	}

	// Get existing local files
	existingLfs, _, err := db_bridge.GetLocalFiles(as.db)
	if err != nil {
		as.logger.Error().Err(err).Msg("autoscanner: Failed to get existing local files")
		return
	}

	// Get the latest shelved local files
	existingShelvedLfs, err := db_bridge.GetShelvedLocalFiles(as.db)
	if err != nil {
		as.logger.Error().Err(err).Msg("autoscanner: Failed to get existing shelved local files")
	}

	// Create a new scan logger
	var scanLogger *scanner.ScanLogger
	if as.logsDir != "" {
		scanLogger, err = scanner.NewScanLogger(as.logsDir)
		if err != nil {
			as.logger.Error().Err(err).Msg("autoscanner: Failed to create scan logger")
			return
		}
		defer scanLogger.Done()
	}

	// Create a new scanner
	sc := scanner.Scanner{
		DirPath:                    settings.Library.LibraryPath,
		OtherDirPaths:              settings.Library.LibraryPaths,
		Enhanced:                   true,
		EnhanceWithOfflineDatabase: true, // Match against the full catalog without AniList per-title calls.
		PlatformRef:                as.platformRef,
		Logger:                     as.logger,
		WSEventManager:             as.wsEventManager,
		ExistingLocalFiles:         existingLfs,
		SkipLockedFiles:            true, // Skip locked files by default.
		SkipIgnoredFiles:           true,
		ScanSummaryLogger:          scanSummaryLogger,
		ScanLogger:                 scanLogger,
		MetadataProviderRef:        as.metadataProviderRef,
		MatchingThreshold:          as.settings.ScannerMatchingThreshold,
		MatchingAlgorithm:          as.settings.ScannerMatchingAlgorithm,
		WithShelving:               true,
		ExistingShelvedFiles:       existingShelvedLfs,
		ConfigAsString:             as.settings.ScannerConfig,
		AnimeCollection:            as.getAnimeCollection(),
		Incremental:                true,
	}

	allLfs, err := sc.Scan(context.Background())
	if err != nil {
		if errors.Is(err, scanner.ErrNoLocalFiles) {
			return
		}

		as.logger.Error().Err(err).Msg("autoscanner: Failed to scan library")
		return
	}

	if as.db != nil && (len(allLfs) > 0 || CanPersistEmptyLibrary(settings.Library)) {
		as.logger.Trace().Msg("autoscanner: Updating local files")

		// Insert the local files
		_, err = db_bridge.InsertLocalFiles(as.db, allLfs)
		if err != nil {
			as.logger.Error().Err(err).Msg("autoscanner: failed to insert local files")
			return
		}
	}

	if as.db != nil {
		as.logger.Trace().Msg("autoscanner: Updating shelved local files")
		// Save the shelved local files
		err = db_bridge.SaveShelvedLocalFiles(as.db, sc.GetShelvedLocalFiles())
		if err != nil {
			as.logger.Error().Err(err).Msg("autoscanner: failed to save shelved local files")
		}
	}

	// Save the scan summary
	err = db_bridge.InsertScanSummary(as.db, scanSummaryLogger.GenerateSummary())
	if err != nil {
		as.logger.Error().Err(err).Msg("autoscanner: failed to insert scan summary")
	}

	// Refresh the queue
	go as.autoDownloader.CleanUpDownloadedItems()

	// Only refresh the AniList collection when the scan found new or unmatched files.
	if as.onRefreshCollection != nil && sc.HasNewFiles() {
		go as.onRefreshCollection()
	}

	for _, lf := range allLfs {
		if lf.MediaId == 0 && !lf.Ignored {
			unmatchedCount++
		}
	}
	if unmatchedCount > 0 {
		notifier.GlobalNotifier.Notify(notifier.AutoScanner, fmt.Sprintf("%d file(s) could not be matched. Use \"Resolve unmatched\" in Seanime to review them.", unmatchedCount))
	} else {
		notifier.GlobalNotifier.Notify(notifier.AutoScanner, "Your library has been scanned.")
	}

	return
}

// CanPersistEmptyLibrary prevents an unmounted or unavailable library path from wiping local files.
func CanPersistEmptyLibrary(library *models.LibrarySettings) bool {
	for _, path := range library.GetLibraryPaths() {
		if path != "" && !filesystem.FileExists(path) {
			return false
		}
	}
	return true
}
