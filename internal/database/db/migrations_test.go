package db

import (
	"os"
	"path/filepath"
	"testing"

	"seanime/internal/database/models"

	"github.com/glebarez/sqlite"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// preparePreMigrationDB returns a database that looks like an upgraded install:
// the unique indexes are gone and duplicate rows exist.
func preparePreMigrationDB(t *testing.T) (*Database, string) {
	t.Helper()
	t.Setenv("TEST_ENV", "")
	logger := zerolog.Nop()
	dataDir := t.TempDir()

	database, err := NewDatabase(dataDir, "migration_test", &logger)
	require.NoError(t, err)
	sqlitePath := filepath.Join(dataDir, "migration_test.db")

	for _, m := range uniqueIndexMigrations {
		require.NoError(t, database.Gorm().Migrator().DropIndex(m.model, m.index))
	}
	database.refreshUniqueIndexesReady()

	gormdb := database.Gorm()
	require.NoError(t, gormdb.Create(&models.AutoSelectProfile{BaseModel: models.BaseModel{ID: 1}, MediaID: 42, Value: []byte("live")}).Error)
	require.NoError(t, gormdb.Create(&models.AutoSelectProfile{BaseModel: models.BaseModel{ID: 2}, MediaID: 42, Value: []byte("stale")}).Error)
	require.NoError(t, gormdb.Create(&models.AutoSelectProfile{BaseModel: models.BaseModel{ID: 3}, MediaID: 7, Value: []byte("distinct")}).Error)

	require.NoError(t, gormdb.Create(&models.DebridTorrentItem{BaseModel: models.BaseModel{ID: 1}, TorrentItemID: "t1", Destination: "live"}).Error)
	require.NoError(t, gormdb.Create(&models.DebridTorrentItem{BaseModel: models.BaseModel{ID: 2}, TorrentItemID: "t1", Destination: "stale"}).Error)
	require.NoError(t, gormdb.Create(&models.DebridTorrentItem{BaseModel: models.BaseModel{ID: 3}, TorrentItemID: "t2", Destination: "distinct"}).Error)

	require.NoError(t, gormdb.Create(&models.TorrentstreamHistory{BaseModel: models.BaseModel{ID: 1}, MediaId: 7, Torrent: []byte("live")}).Error)
	require.NoError(t, gormdb.Create(&models.TorrentstreamHistory{BaseModel: models.BaseModel{ID: 2}, MediaId: 7, Torrent: []byte("stale")}).Error)
	require.NoError(t, gormdb.Create(&models.TorrentstreamHistory{BaseModel: models.BaseModel{ID: 3}, MediaId: 8, Torrent: []byte("distinct")}).Error)

	return database, sqlitePath
}

func TestUniqueIndexMigrationKeepsLiveRowsAndIsIdempotent(t *testing.T) {
	database, sqlitePath := preparePreMigrationDB(t)
	gormdb := database.Gorm()

	// A file on disk must never be touched by the migration.
	sentinel := filepath.Join(filepath.Dir(sqlitePath), "episode.mkv")
	require.NoError(t, os.WriteFile(sentinel, []byte("video"), 0644))
	// Unrelated tables must be left alone.
	require.NoError(t, gormdb.Create(&models.ScanSummary{Value: []byte("summary")}).Error)

	dup, err := database.HasDuplicateRows()
	require.NoError(t, err)
	require.True(t, dup)
	require.Equal(t, "pending", database.UniqueIndexMigrationState())

	require.NoError(t, database.RunUniqueIndexMigration())

	require.True(t, database.UniqueIndexesReady())
	require.Equal(t, "completed", database.UniqueIndexMigrationState())

	// The lowest id survives: it is the row the old First() reads and updates used.
	var profile models.AutoSelectProfile
	require.NoError(t, gormdb.Where("media_id = ?", 42).First(&profile).Error)
	require.EqualValues(t, 1, profile.ID)
	require.Equal(t, "live", string(profile.Value))
	var profileCount int64
	require.NoError(t, gormdb.Model(&models.AutoSelectProfile{}).Count(&profileCount).Error)
	require.EqualValues(t, 2, profileCount, "only the duplicate row is deleted")

	var debridItem models.DebridTorrentItem
	require.NoError(t, gormdb.Where("torrent_item_id = ?", "t1").First(&debridItem).Error)
	require.EqualValues(t, 1, debridItem.ID)
	require.Equal(t, "live", debridItem.Destination)

	var history models.TorrentstreamHistory
	require.NoError(t, gormdb.Where("media_id = ?", 7).First(&history).Error)
	require.EqualValues(t, 1, history.ID)
	require.Equal(t, "live", string(history.Torrent))

	var summaryCount int64
	require.NoError(t, gormdb.Model(&models.ScanSummary{}).Count(&summaryCount).Error)
	require.EqualValues(t, 1, summaryCount, "unrelated tables are untouched")

	require.FileExists(t, sentinel)

	// The backup holds the pre-migration state.
	backups, err := filepath.Glob(sqlitePath + ".pre-migration-*.bak")
	require.NoError(t, err)
	require.Len(t, backups, 1)
	backupDB, err := gorm.Open(sqlite.Open(backups[0]), &gorm.Config{})
	require.NoError(t, err)
	var backupCount int64
	require.NoError(t, backupDB.Model(&models.AutoSelectProfile{}).Count(&backupCount).Error)
	require.EqualValues(t, 3, backupCount, "backup should hold the pre-migration rows")

	// A second run changes nothing and creates no second backup.
	require.NoError(t, database.RunUniqueIndexMigration())
	backups, err = filepath.Glob(sqlitePath + ".pre-migration-*.bak")
	require.NoError(t, err)
	require.Len(t, backups, 1)
	require.NoError(t, gormdb.Model(&models.AutoSelectProfile{}).Count(&profileCount).Error)
	require.EqualValues(t, 2, profileCount)
}

func TestUniqueIndexMigrationDeclineKeepsLegacyBehavior(t *testing.T) {
	database, _ := preparePreMigrationDB(t)
	gormdb := database.Gorm()

	require.NoError(t, database.DeclineUniqueIndexMigration())
	require.Equal(t, "declined", database.UniqueIndexMigrationState())
	require.False(t, database.UniqueIndexesReady())

	// The fallback upsert updates the live (lowest id) row instead of inserting a duplicate.
	require.NoError(t, database.UpsertDebridTorrentItem(&models.DebridTorrentItem{TorrentItemID: "t1", Destination: "updated"}))
	var count int64
	require.NoError(t, gormdb.Model(&models.DebridTorrentItem{}).Where("torrent_item_id = ?", "t1").Count(&count).Error)
	require.EqualValues(t, 2, count, "duplicates are untouched before the migration")
	var item models.DebridTorrentItem
	require.NoError(t, gormdb.Where("torrent_item_id = ?", "t1").First(&item).Error)
	require.EqualValues(t, 1, item.ID)
	require.Equal(t, "updated", item.Destination)
}
