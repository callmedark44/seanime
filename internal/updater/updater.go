package updater

import (
	"net/http"
	"seanime/internal/events"
	"seanime/internal/util"
	"seanime/internal/util/netproxy"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"github.com/samber/mo"
)

const (
	PatchRelease = "patch"
	MinorRelease = "minor"
	MajorRelease = "major"
)

type (
	Updater struct {
		CurrentVersion      string
		hasCheckedForUpdate bool
		LatestRelease       *Release
		checkForUpdate      bool
		UpdateChannel       string

		logger         *zerolog.Logger
		client         *http.Client
		wsEventManager mo.Option[events.WSEventManagerInterface]
		announcements  []Announcement
		mu             sync.Mutex
	}

	Update struct {
		Release        *Release `json:"release,omitempty"`
		CurrentVersion string   `json:"current_version,omitempty"`
		Type           string   `json:"type"`
	}
)

func New(currVersion string, logger *zerolog.Logger, wsEventManager events.WSEventManagerInterface) *Updater {
	transport := &http.Transport{
		Proxy:                 netproxy.Func,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = t.Clone()
		transport.Proxy = netproxy.Func
	}

	ret := &Updater{
		CurrentVersion:      currVersion,
		hasCheckedForUpdate: false,
		checkForUpdate:      true,
		UpdateChannel:       "github",

		logger: logger,
		client: &http.Client{
			Timeout:   time.Second * 10,
			Transport: transport,
		},
		wsEventManager: mo.None[events.WSEventManagerInterface](),
	}

	if wsEventManager != nil {
		ret.wsEventManager = mo.Some[events.WSEventManagerInterface](wsEventManager)
	}

	return ret
}

func (u *Updater) GetLatestUpdate() (*Update, error) {
	u.mu.Lock()
	check, channel := u.checkForUpdate, u.UpdateChannel
	u.mu.Unlock()

	if !check {
		return nil, nil
	}

	rl, err := u.GetLatestRelease(channel)
	if err != nil {
		return nil, err
	}

	if rl == nil || rl.TagName == "" {
		return nil, nil
	}

	if !rl.Released {
		return nil, nil
	}

	newV := strings.TrimPrefix(rl.TagName, "v")
	updateTypeI, shouldUpdate := util.CompareVersion(u.CurrentVersion, newV)
	if !shouldUpdate {
		return nil, nil
	}

	updateType := ""
	if updateTypeI == -1 {
		updateType = PatchRelease
	} else if updateTypeI == -2 {
		updateType = MinorRelease
	} else if updateTypeI == -3 {
		updateType = MajorRelease
	}

	return &Update{
		Release:        rl,
		CurrentVersion: u.CurrentVersion,
		Type:           updateType,
	}, nil
}

func (u *Updater) ShouldRefetchReleases() {
	u.mu.Lock()
	u.hasCheckedForUpdate = false
	u.mu.Unlock()

	if u.wsEventManager.IsPresent() {
		// Tell the client to send a request to fetch the latest release
		u.wsEventManager.MustGet().SendEvent(events.CheckForUpdates, nil)
	}
}

func (u *Updater) SetEnabled(checkForUpdate bool) {
	u.mu.Lock()
	u.checkForUpdate = checkForUpdate
	u.mu.Unlock()
}

func (u *Updater) GetUpdateChannel() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.UpdateChannel
}

func (u *Updater) SetUpdateChannel(channel string) {
	u.mu.Lock()
	u.UpdateChannel = channel
	u.mu.Unlock()
}

func (u *Updater) getLatestRelease() *Release {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.LatestRelease
}

//////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

// GetLatestRelease returns the latest release from the specified channel.
func (u *Updater) GetLatestRelease(channel string) (*Release, error) {
	u.mu.Lock()
	if u.hasCheckedForUpdate {
		release := u.LatestRelease
		u.mu.Unlock()
		return release, nil
	}
	u.mu.Unlock()

	fallbackChannel, ok := u.fetchGithubStatus()
	// if github is down, use fallback channel
	if !ok {
		u.mu.Lock()
		u.UpdateChannel = fallbackChannel
		u.mu.Unlock()
		channel = fallbackChannel
	}

	release, err := u.fetchLatestRelease(channel)
	if err != nil {
		return nil, err
	}

	u.mu.Lock()
	u.hasCheckedForUpdate = true
	u.LatestRelease = release
	u.mu.Unlock()
	return release, nil
}
