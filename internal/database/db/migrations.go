package db

import (
	"fmt"
	"time"

	"seanime/internal/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const uniqueIndexMigrationName = "unique-indexes"

type uniqueIndexMigration struct {
	model any
	key   string
	index string
}

// uniqueIndexMigrations lists the natural keys that get a unique index.
var uniqueIndexMigrations = []uniqueIndexMigration{
	{&models.AutoSelectProfile{}, "media_id", "idx_auto_select_profile_media"},
	{&models.DebridTorrentItem{}, "torrent_item_id", "idx_debrid_torrent_item_torrent_item"},
	{&models.TorrentstreamHistory{}, "media_id", "idx_torrentstream_history_media"},
}

func (db *Database) refreshUniqueIndexesReady() {
	ready := true
	for _, m := range uniqueIndexMigrations {
		if !db.gormdb.Migrator().HasIndex(m.model, m.index) {
			ready = false
			break
		}
	}
	db.uniqueIndexes.Store(ready)
}

func hasDuplicateRows(gormdb *gorm.DB, model any, key string) (bool, error) {
	rows, err := gormdb.Model(model).Select(key).Group(key).Having("COUNT(*) > 1").Limit(1).Rows()
	if err != nil {
		return false, err
	}
	defer rows.Close()
	return rows.Next(), rows.Err()
}

// HasDuplicateRows reports whether any migrated table has duplicate natural keys.
func (db *Database) HasDuplicateRows() (bool, error) {
	for _, m := range uniqueIndexMigrations {
		if !db.gormdb.Migrator().HasTable(m.model) {
			continue
		}
		dup, err := hasDuplicateRows(db.gormdb, m.model, m.key)
		if err != nil || dup {
			return dup, err
		}
	}
	return false, nil
}

// ensureUniqueIndexes creates the indexes when doing so cannot delete anything.
// When duplicates exist the migration waits for the user's decision.
func (db *Database) ensureUniqueIndexes() error {
	if db.UniqueIndexesReady() {
		return nil
	}
	dup, err := db.HasDuplicateRows()
	if err != nil {
		return err
	}
	if dup {
		return nil
	}
	if err := db.createUniqueIndexes(db.gormdb); err != nil {
		return err
	}
	db.refreshUniqueIndexesReady()
	return nil
}

func (db *Database) createUniqueIndexes(gormdb *gorm.DB) error {
	for _, m := range uniqueIndexMigrations {
		if !gormdb.Migrator().HasTable(m.model) {
			continue
		}
		if gormdb.Migrator().HasIndex(m.model, m.index) {
			continue
		}
		stmt := &gorm.Statement{DB: gormdb}
		if err := stmt.Parse(m.model); err != nil {
			return err
		}
		// The index is no longer declared on the model (it is opt-in), so create it directly.
		if err := gormdb.Exec(fmt.Sprintf("CREATE UNIQUE INDEX IF NOT EXISTS %s ON %s (%s)", m.index, stmt.Schema.Table, m.key)).Error; err != nil {
			return err
		}
	}
	return nil
}

// UniqueIndexMigrationState returns "pending", "declined" or "completed".
func (db *Database) UniqueIndexMigrationState() string {
	if db.UniqueIndexesReady() {
		return "completed"
	}
	var record models.DbMigration
	err := db.gormdb.Where("name = ?", uniqueIndexMigrationName).First(&record).Error
	if err == nil && record.Status == "declined" {
		return "declined"
	}
	return "pending"
}

func (db *Database) setUniqueIndexMigrationStatus(status string) error {
	return db.gormdb.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoUpdates: clause.AssignmentColumns([]string{"status", "updated_at"}),
	}).Create(&models.DbMigration{Name: uniqueIndexMigrationName, Status: status}).Error
}

// DeclineUniqueIndexMigration records that the user declined the migration.
// It is not prompted again; the option stays available in the settings.
func (db *Database) DeclineUniqueIndexMigration() error {
	return db.setUniqueIndexMigrationStatus("declined")
}

// RunUniqueIndexMigration backs up the database, removes duplicate rows and
// creates the unique indexes. The lowest id per key is kept: it is the row the
// First()-based reads and updates used. Only rows in the three migrated tables
// are deleted; nothing on disk is touched.
func (db *Database) RunUniqueIndexMigration() error {
	if db.UniqueIndexesReady() {
		return nil
	}

	if !db.isMemory {
		backupPath := fmt.Sprintf("%s.pre-migration-%s.bak", db.sqlitePath, time.Now().Format("20060102-150405"))
		if err := db.gormdb.Exec("VACUUM INTO ?", backupPath).Error; err != nil {
			return fmt.Errorf("could not back up database, nothing was migrated: %w", err)
		}
		db.Logger.Info().Str("backup", backupPath).Msg("db: Backed up database before unique-index migration")
	}

	if err := db.gormdb.Transaction(func(tx *gorm.DB) error {
		for _, m := range uniqueIndexMigrations {
			if !tx.Migrator().HasTable(m.model) || tx.Migrator().HasIndex(m.model, m.index) {
				continue
			}
			sub := tx.Model(m.model).Select("MIN(id)").Group(m.key)
			if err := tx.Where("id NOT IN (?)", sub).Delete(m.model).Error; err != nil {
				return err
			}
		}
		return db.createUniqueIndexes(tx)
	}); err != nil {
		return err
	}

	db.refreshUniqueIndexesReady()
	return db.setUniqueIndexMigrationStatus("completed")
}
