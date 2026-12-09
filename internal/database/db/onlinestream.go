package db

import (
	"fmt"
	"seanime/internal/database/models"
	"seanime/internal/util/result"

	"gorm.io/gorm"
)

var onlinestreamMappingCache = result.NewMap[string, *models.OnlinestreamMapping]()

func formatOnlinestreamMappingCacheKey(provider string, mediaId int) string {
	return fmt.Sprintf("%s$%d", provider, mediaId)
}

func (db *Database) GetOnlinestreamMapping(provider string, mediaId int) (*models.OnlinestreamMapping, bool) {

	if res, ok := onlinestreamMappingCache.Get(formatOnlinestreamMappingCacheKey(provider, mediaId)); ok {
		return res, true
	}

	var res models.OnlinestreamMapping
	// Last, not First: if duplicate rows exist from older versions, the newest wins
	err := db.gormdb.Where("provider = ? AND media_id = ?", provider, mediaId).Last(&res).Error
	if err != nil {
		return nil, false
	}

	onlinestreamMappingCache.Set(formatOnlinestreamMappingCacheKey(provider, mediaId), &res)

	return &res, true
}

func (db *Database) InsertOnlinestreamMapping(provider string, mediaId int, animeId string) error {
	mapping := models.OnlinestreamMapping{
		Provider: provider,
		MediaID:  mediaId,
		AnimeID:  animeId,
	}

	// Replace any existing mapping instead of appending a duplicate row
	err := db.gormdb.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("provider = ? AND media_id = ?", provider, mediaId).Delete(&models.OnlinestreamMapping{}).Error; err != nil {
			return err
		}
		return tx.Create(&mapping).Error
	})
	if err != nil {
		return err
	}

	onlinestreamMappingCache.Set(formatOnlinestreamMappingCacheKey(provider, mediaId), &mapping)

	return nil
}

func (db *Database) DeleteOnlinestreamMapping(provider string, mediaId int) error {
	err := db.gormdb.Where("provider = ? AND media_id = ?", provider, mediaId).Delete(&models.OnlinestreamMapping{}).Error
	if err != nil {
		return err
	}

	onlinestreamMappingCache.Delete(formatOnlinestreamMappingCacheKey(provider, mediaId))
	return nil
}
