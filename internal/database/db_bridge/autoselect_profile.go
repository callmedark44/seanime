package db_bridge

import (
	"errors"
	"seanime/internal/database/db"
	"seanime/internal/database/models"
	"seanime/internal/library/anime"

	"github.com/goccy/go-json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func FindAutoSelectProfile(db *db.Database) (*anime.AutoSelectProfile, bool) {
	profile, err := GetAutoSelectProfile(db)
	return profile, err == nil && profile.DbID != 0
}

func FindAutoSelectProfileForMedia(db *db.Database, mediaID int) (*anime.AutoSelectProfile, bool) {
	profile, err := GetAutoSelectProfileForMedia(db, mediaID)
	return profile, err == nil && profile.DbID != 0
}

// GetAutoSelectProfile returns the global autoselect profile if it exists
func GetAutoSelectProfile(db *db.Database) (*anime.AutoSelectProfile, error) {
	return getAutoSelectProfile(db, 0)
}

// GetAutoSelectProfileForMedia returns the per-anime profile, or the global profile if none exists
func GetAutoSelectProfileForMedia(db *db.Database, mediaID int) (*anime.AutoSelectProfile, error) {
	if mediaID > 0 {
		profile, err := getAutoSelectProfile(db, mediaID)
		if err != nil {
			return nil, err
		}
		if profile.DbID != 0 {
			return profile, nil
		}
	}
	return GetAutoSelectProfile(db)
}

func getAutoSelectProfile(db *db.Database, mediaID int) (*anime.AutoSelectProfile, error) {
	var res models.AutoSelectProfile
	err := db.Gorm().Where("media_id = ?", mediaID).First(&res).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &anime.AutoSelectProfile{MediaID: mediaID}, nil
		}
		return nil, err
	}

	// Unmarshal the data
	var profile anime.AutoSelectProfile
	if err := json.Unmarshal(res.Value, &profile); err != nil {
		return nil, err
	}
	profile.DbID = res.ID
	profile.MediaID = res.MediaID

	return &profile, nil
}

// SaveAutoSelectProfile saves or updates the autoselect profile for its MediaID.
// MediaID 0 is the global profile.
func SaveAutoSelectProfile(db *db.Database, profile *anime.AutoSelectProfile) error {
	// Marshal the data
	bytes, err := json.Marshal(profile)
	if err != nil {
		return err
	}

	if db.UniqueIndexesReady() {
		return db.Gorm().Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "media_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
		}).Create(&models.AutoSelectProfile{
			MediaID: profile.MediaID,
			Value:   bytes,
		}).Error
	}

	// Pre-migration fallback (no unique index yet)
	var existing models.AutoSelectProfile
	err = db.Gorm().Where("media_id = ?", profile.MediaID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return db.Gorm().Create(&models.AutoSelectProfile{
			MediaID: profile.MediaID,
			Value:   bytes,
		}).Error
	} else if err != nil {
		return err
	}
	return db.Gorm().Model(&models.AutoSelectProfile{}).
		Where("id = ?", existing.ID).
		Update("value", bytes).Error
}

// DeleteAutoSelectProfile deletes the autoselect profile.
// If mediaID is provided, only that profile is deleted. Otherwise all profiles are deleted.
func DeleteAutoSelectProfile(db *db.Database, mediaID ...int) error {
	if len(mediaID) > 0 {
		return db.Gorm().Where("media_id = ?", mediaID[0]).Delete(&models.AutoSelectProfile{}).Error
	}
	return db.Gorm().Where("1 = 1").Delete(&models.AutoSelectProfile{}).Error
}
