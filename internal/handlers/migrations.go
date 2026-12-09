package handlers

import (
	"github.com/labstack/echo/v4"
)

type UniqueIndexMigrationInfo struct {
	Status        string `json:"status"`        // pending, declined, completed
	HasDuplicates bool   `json:"hasDuplicates"` // whether rows would be removed
}

// HandleGetUniqueIndexMigration
//
//	@summary returns the state of the optional unique-index migration.
//	@desc The client shows a one-time prompt when the status is pending and duplicates exist.
//	@desc Once declined, the option remains available in the settings until the migration runs.
//	@route /api/v1/migrations/unique-indexes [GET]
//	@returns handlers.UniqueIndexMigrationInfo
func (h *Handler) HandleGetUniqueIndexMigration(c echo.Context) error {
	hasDuplicates, err := h.App.Database.HasDuplicateRows()
	if err != nil {
		return h.RespondWithError(c, err)
	}
	return h.RespondWithData(c, &UniqueIndexMigrationInfo{
		Status:        h.App.Database.UniqueIndexMigrationState(),
		HasDuplicates: hasDuplicates,
	})
}

// HandleRunUniqueIndexMigration
//
//	@summary runs the optional unique-index migration.
//	@desc Backs up the database, removes duplicate rows (keeping the row in use) and adds unique indexes.
//	@desc The migration option disappears from the settings once it completes.
//	@route /api/v1/migrations/unique-indexes [POST]
//	@returns bool
func (h *Handler) HandleRunUniqueIndexMigration(c echo.Context) error {
	if err := h.App.Database.RunUniqueIndexMigration(); err != nil {
		return h.RespondWithError(c, err)
	}
	return h.RespondWithData(c, true)
}

// HandleDeclineUniqueIndexMigration
//
//	@summary declines the optional unique-index migration.
//	@desc The prompt will not be shown again; the migration stays available in the settings.
//	@route /api/v1/migrations/unique-indexes/decline [POST]
//	@returns bool
func (h *Handler) HandleDeclineUniqueIndexMigration(c echo.Context) error {
	if err := h.App.Database.DeclineUniqueIndexMigration(); err != nil {
		return h.RespondWithError(c, err)
	}
	return h.RespondWithData(c, true)
}
