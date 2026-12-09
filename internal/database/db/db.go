package db

import (
	"fmt"
	"os"
	"path/filepath"
	"seanime/internal/database/models"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/rs/zerolog"
	"github.com/samber/mo"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

var memoryDBSeq atomic.Uint64

type Database struct {
	gormdb           *gorm.DB
	Logger           *zerolog.Logger
	CurrMediaFillers mo.Option[map[int]*MediaFillerItem]
	cleanupManager   *CleanupManager
	settingsMu       sync.Mutex
	sqlitePath       string
	isMemory         bool
	uniqueIndexes    atomic.Bool
}

// UniqueIndexesReady reports whether the unique indexes backing the upserts exist.
func (db *Database) UniqueIndexesReady() bool {
	return db.uniqueIndexes.Load()
}

func (db *Database) Gorm() *gorm.DB {
	return db.gormdb
}

func NewDatabase(appDataDir, dbName string, logger *zerolog.Logger) (*Database, error) {

	// Set the SQLite database path
	var sqlitePath string
	isMemory := os.Getenv("TEST_ENV") == "true" || appDataDir == ""
	if isMemory {
		// A shared-cache in-memory database so every pooled connection sees the same data
		sqlitePath = fmt.Sprintf("file:memdb_%d?mode=memory&cache=shared", memoryDBSeq.Add(1))
	} else {
		sqlitePath = filepath.Join(appDataDir, dbName+".db")
	}

	// The modernc driver only understands _pragma (not _busy_timeout/_journal_mode/...)
	pragmaParams := "_pragma=busy_timeout(30000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=cache_size(1000)&_pragma=foreign_keys(1)"
	dsn := sqlitePath + "?" + pragmaParams
	if strings.Contains(sqlitePath, "?") {
		dsn = sqlitePath + "&" + pragmaParams
	}

	// Connect to the SQLite database with optimized settings
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: gormlogger.New(
			logger,
			gormlogger.Config{
				SlowThreshold:             time.Second,
				LogLevel:                  gormlogger.Error,
				IgnoreRecordNotFoundError: true,
				ParameterizedQueries:      false,
				Colorful:                  true,
			},
		),
	})
	if err != nil {
		return nil, err
	}

	// Configure connection pool
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}

	sqlDB.SetMaxOpenConns(3)
	sqlDB.SetMaxIdleConns(2)
	if isMemory {
		// Keep at least one connection open so the shared in-memory database survives
		sqlDB.SetConnMaxLifetime(0)
	} else {
		sqlDB.SetConnMaxLifetime(time.Hour)
	}

	// Migrate tables
	err = migrateTables(db)
	if err != nil {
		logger.Fatal().Err(err).Msg("db: Failed to perform auto migration")
		return nil, err
	}

	logger.Info().Str("name", fmt.Sprintf("%s.db", dbName)).Msg("db: Database instantiated")

	database := &Database{
		gormdb:           db,
		Logger:           logger,
		CurrMediaFillers: mo.None[map[int]*MediaFillerItem](),
		sqlitePath:       sqlitePath,
		isMemory:         isMemory,
	}
	database.refreshUniqueIndexesReady()

	// Create the unique indexes automatically when doing so cannot delete anything.
	// When duplicates exist, the user is asked before rows are removed.
	if err := database.ensureUniqueIndexes(); err != nil {
		logger.Warn().Err(err).Msg("db: Could not prepare unique indexes")
	}

	// Initialize cleanup manager
	database.cleanupManager = NewCleanupManager(database.gormdb, database.Logger)

	return database, nil
}

// MigrateTables performs auto migration on the database
func migrateTables(db *gorm.DB) error {
	err := db.AutoMigrate(
		&models.LocalFiles{},
		&models.ShelvedLocalFiles{},
		&models.Settings{},
		&models.Account{},
		&models.Mal{},
		&models.ScanSummary{},
		&models.AutoSelectProfile{},
		&models.DbMigration{},
		&models.AutoDownloaderRule{},
		&models.AutoDownloaderProfile{},
		&models.AutoDownloaderItem{},
		&models.SilencedMediaEntry{},
		&models.Theme{},
		&models.PlaylistEntry{}, // Legacy playlists
		&models.Playlist{},
		&models.ChapterDownloadQueueItem{},
		&models.TorrentstreamSettings{},
		&models.TorrentstreamHistory{},
		&models.MediastreamSettings{},
		&models.MediaFiller{},
		&models.MangaMapping{},
		&models.MangaAutoDownloadEntry{},
		&models.OnlinestreamMapping{},
		&models.DebridSettings{},
		&models.DummyDebridSettings{},
		&models.DebridTorrentItem{},
		&models.DebridTransferHash{},
		&models.PluginData{},
		&models.CustomSourceCollection{},
		&models.CustomSourceIdentifier{},
		&models.MediaMetadataParent{},
		&models.LocalTorrent{},
		//&models.MangaChapterContainer{},
	)
	if err != nil {

		return err
	}

	return nil
}

// RunDatabaseCleanup runs all database cleanup operations
func (db *Database) RunDatabaseCleanup() {
	db.cleanupManager.RunAllCleanupOperations()
}
