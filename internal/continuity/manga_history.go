package continuity

import (
	"fmt"
	"seanime/internal/util"
	"seanime/internal/util/filecache"
	"strconv"
	"time"
)

const (
	MangaHistoryBucketName = "manga_history"
	MaxMangaHistoryItems   = 100
)

type (
	MangaHistoryItem struct {
		MediaId       int       `json:"mediaId"`
		Provider      string    `json:"provider"`
		ChapterId     string    `json:"chapterId"`
		ChapterNumber string    `json:"chapterNumber,omitempty"`
		PageIndex     int       `json:"pageIndex"`
		TotalPages    int       `json:"totalPages"`
		TimeAdded     time.Time `json:"timeAdded"`
		TimeUpdated   time.Time `json:"timeUpdated"`
	}

	MangaHistoryItemResponse struct {
		Item  *MangaHistoryItem `json:"item"`
		Found bool              `json:"found"`
	}

	UpdateMangaHistoryItemOptions struct {
		MediaId       int    `json:"mediaId"`
		Provider      string `json:"provider"`
		ChapterId     string `json:"chapterId"`
		ChapterNumber string `json:"chapterNumber"`
		PageIndex     int    `json:"pageIndex"`
		TotalPages    int    `json:"totalPages"`
	}
)

// UpdateMangaHistoryItem creates or updates the resume position for a manga.
func (m *Manager) UpdateMangaHistoryItem(opts *UpdateMangaHistoryItemOptions) (err error) {
	if m == nil || opts == nil || opts.MediaId <= 0 || opts.Provider == "" || opts.ChapterId == "" || opts.PageIndex < 0 {
		return fmt.Errorf("continuity: Invalid manga history item")
	}

	defer util.HandlePanicInModuleWithError("continuity/UpdateMangaHistoryItem", &err)

	now := time.Now()
	item := &MangaHistoryItem{
		MediaId:       opts.MediaId,
		Provider:      opts.Provider,
		ChapterId:     opts.ChapterId,
		ChapterNumber: opts.ChapterNumber,
		PageIndex:     opts.PageIndex,
		TotalPages:    opts.TotalPages,
		TimeAdded:     now,
		TimeUpdated:   now,
	}

	var existing *MangaHistoryItem
	if found, _ := m.fileCacher.Get(*m.mangaHistoryFileCacheBucket, strconv.Itoa(opts.MediaId), &existing); found && existing != nil {
		item.TimeAdded = existing.TimeAdded
	}

	if err := m.fileCacher.Set(*m.mangaHistoryFileCacheBucket, strconv.Itoa(opts.MediaId), item); err != nil {
		return err
	}

	return m.trimMangaHistoryItems()
}

// GetMangaHistoryItem returns the resume position for a manga.
func (m *Manager) GetMangaHistoryItem(mediaId int) (ret *MangaHistoryItemResponse) {
	ret = &MangaHistoryItemResponse{}

	if m == nil || mediaId <= 0 {
		return ret
	}

	defer util.HandlePanicInModuleThen("continuity/GetMangaHistoryItem", func() {
		ret = &MangaHistoryItemResponse{}
	})

	var item *MangaHistoryItem
	found, _ := m.fileCacher.Get(*m.mangaHistoryFileCacheBucket, strconv.Itoa(mediaId), &item)
	if !found || item == nil {
		return ret
	}

	ret.Item = item
	ret.Found = true
	return ret
}

// GetMangaHistory returns all manga resume positions.
func (m *Manager) GetMangaHistory() (ret map[int]*MangaHistoryItem) {
	ret = make(map[int]*MangaHistoryItem)

	if m == nil {
		return ret
	}

	defer util.HandlePanicInModuleThen("continuity/GetMangaHistory", func() {
		ret = make(map[int]*MangaHistoryItem)
	})

	items, err := filecache.GetAll[*MangaHistoryItem](m.fileCacher, *m.mangaHistoryFileCacheBucket)
	if err != nil {
		return ret
	}

	for key, item := range items {
		id, err := strconv.Atoi(key)
		if err != nil || item == nil {
			continue
		}
		ret[id] = item
	}

	return ret
}

// DeleteMangaHistoryItem removes the resume position for a manga.
func (m *Manager) DeleteMangaHistoryItem(mediaId int) (err error) {
	if m == nil || mediaId <= 0 {
		return nil
	}

	defer util.HandlePanicInModuleWithError("continuity/DeleteMangaHistoryItem", &err)

	return m.fileCacher.Delete(*m.mangaHistoryFileCacheBucket, strconv.Itoa(mediaId))
}

func (m *Manager) trimMangaHistoryItems() error {
	defer util.HandlePanicInModuleThen("continuity/TrimMangaHistoryItems", func() {})

	items, err := filecache.GetAll[*MangaHistoryItem](m.fileCacher, *m.mangaHistoryFileCacheBucket)
	if err != nil {
		return fmt.Errorf("continuity: Failed to get manga history items: %w", err)
	}

	if len(items) > MaxMangaHistoryItems {
		var oldestKey string
		for key := range items {
			if oldestKey == "" || items[key].TimeUpdated.Before(items[oldestKey].TimeUpdated) {
				oldestKey = key
			}
		}
		if err := m.fileCacher.Delete(*m.mangaHistoryFileCacheBucket, oldestKey); err != nil {
			return fmt.Errorf("continuity: Failed to remove oldest manga history item: %w", err)
		}
	}

	return nil
}
