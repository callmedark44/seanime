package handlers

import (
	"bufio"
	"errors"
	"net/http"
	"runtime"
	"seanime/internal/updater"
	"seanime/internal/util/result"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/labstack/echo/v4"
	"github.com/samber/lo"
)

// HandleInstallLatestUpdate
//
//	@summary installs the latest update.
//	@desc This will install the latest update and launch the new version.
//	@route /api/v1/install-update [POST]
//	@returns handlers.Status
func (h *Handler) HandleInstallLatestUpdate(c echo.Context) error {
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return h.RespondWithError(c, errors.New("self-updating is not supported on mobile platforms"))
	}

	if err := h.guardPrivilegedLocalExecution(c); err != nil {
		return err
	}

	type body struct {
		FallbackDestination string `json:"fallback_destination"`
	}
	var b body
	if err := c.Bind(&b); err != nil {
		return h.RespondWithError(c, err)
	}

	go func() {
		time.Sleep(2 * time.Second)
		h.App.SelfUpdater.StartSelfUpdate(b.FallbackDestination, h.App.Updater.UpdateChannel)
	}()

	status := h.NewStatus(c)
	status.Updating = true

	time.Sleep(1 * time.Second)

	return h.RespondWithData(c, status)
}

// HandleCheckForUpdates
//
//	@summary forces a re-check for updates and returns the result.
//	@desc This resets the update cache and performs a fresh check for updates.
//	@desc If an error occurs, it will return an empty update.
//	@route /api/v1/check-for-updates [POST]
//	@returns updater.Update
func (h *Handler) HandleCheckForUpdates(c echo.Context) error {
	// Temporarily enable update checking (bypasses disableUpdateCheck setting)
	h.App.Updater.SetEnabled(true)
	defer h.App.Updater.SetEnabled(!h.App.Settings.Library.DisableUpdateCheck)

	h.App.Updater.ShouldRefetchReleases()

	update, err := h.App.Updater.GetLatestUpdate()
	if err != nil {
		return h.RespondWithData(c, &updater.Update{})
	}

	return h.RespondWithData(c, update)
}

// HandleGetLatestUpdate
//
//	@summary returns the latest update.
//	@desc This will return the latest update.
//	@desc If an error occurs, it will return an empty update.
//	@route /api/v1/latest-update [GET]
//	@returns updater.Update
func (h *Handler) HandleGetLatestUpdate(c echo.Context) error {
	update, err := h.App.Updater.GetLatestUpdate()
	if err != nil {
		return h.RespondWithData(c, &updater.Update{})
	}

	return h.RespondWithData(c, update)
}

type changelogItem struct {
	Version string   `json:"version"`
	Lines   []string `json:"lines"`
}

var changelogCache = result.NewCache[string, []*changelogItem]()

// Single cache entry: the changelog is the same regardless of the before/after filters,
// which are applied per request after parsing.
const changelogCacheKey = "changelog"

var changelogHTTPClient = &http.Client{Timeout: 15 * time.Second}

// HandleGetChangelog
//
//	@summary returns the changelog for versions greater than or equal to the given version.
//	@route /api/v1/changelog [GET]
//	@param before query string true "The version to get the changelog for."
//	@returns string
func (h *Handler) HandleGetChangelog(c echo.Context) error {
	before := c.QueryParam("before")
	after := c.QueryParam("after")

	changelog, ok := changelogCache.Get(changelogCacheKey)
	if !ok {
		changelog = h.fetchChangelog()
		if changelog == nil {
			return h.RespondWithData(c, []*changelogItem{})
		}
		changelogCache.Set(changelogCacheKey, changelog)
	}

	// e.g. get changelog after 2.7.0
	if after != "" {
		changelog = lo.Filter(changelog, func(item *changelogItem, index int) bool {
			afterVersion, err := semver.NewVersion(after)
			if err != nil {
				return false
			}

			version, err := semver.NewVersion(item.Version)
			if err != nil {
				return false
			}

			return version.GreaterThan(afterVersion)
		})
	}

	// e.g. get changelog before 2.7.0
	if before != "" {
		changelog = lo.Filter(changelog, func(item *changelogItem, index int) bool {
			beforeVersion, err := semver.NewVersion(before)
			if err != nil {
				return false
			}

			version, err := semver.NewVersion(item.Version)
			if err != nil {
				return false
			}

			return version.LessThan(beforeVersion)
		})
	}

	return h.RespondWithData(c, changelog)
}

// fetchChangelog downloads and parses the changelog. Returns nil on error.
func (h *Handler) fetchChangelog() []*changelogItem {
	changelogBody, err := changelogHTTPClient.Get("https://raw.githubusercontent.com/5rahim/seanime/main/CHANGELOG.md")
	if err != nil {
		return nil
	}
	defer changelogBody.Body.Close()

	changelog := []*changelogItem{}

	scanner := bufio.NewScanner(changelogBody.Body)

	var version string
	var body []string
	var blockOpen bool

	for scanner.Scan() {
		line := scanner.Text()

		if strings.HasPrefix(line, "## ") {
			if blockOpen {
				changelog = append(changelog, &changelogItem{
					Version: version,
					Lines:   body,
				})
			}

			version = strings.TrimPrefix(line, "## ")
			version = strings.TrimLeft(version, "v")
			body = []string{}
			blockOpen = true
		} else if blockOpen {
			if strings.TrimSpace(line) == "" {
				continue
			}

			body = append(body, line)
		}
	}

	if blockOpen {
		changelog = append(changelog, &changelogItem{
			Version: version,
			Lines:   body,
		})
	}
	return changelog
}
