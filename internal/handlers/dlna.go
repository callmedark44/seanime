package handlers

import (
	"errors"
	"seanime/internal/dlna"
	"time"

	"github.com/labstack/echo/v4"
)

// HandleGetDLNADevices
//
//	@summary discovers DLNA media renderers on the local network.
//	@route /api/v1/cast/dlna/devices [GET]
//	@returns []dlna.DLNADevice
func (h *Handler) HandleGetDLNADevices(c echo.Context) error {
	devices, err := dlna.Discover(c.Request().Context(), 2*time.Second)
	if err != nil {
		return h.RespondWithError(c, err)
	}
	return h.RespondWithData(c, devices)
}

// HandleConnectDLNADevice
//
//	@summary connects to a discovered DLNA media renderer.
//	@route /api/v1/cast/dlna/connect [POST]
//	@returns bool
func (h *Handler) HandleConnectDLNADevice(c echo.Context) error {
	type body struct {
		DeviceId string `json:"deviceId"`
	}
	var b body
	if err := c.Bind(&b); err != nil {
		return h.RespondWithError(c, err)
	}
	if err := dlna.Connect(b.DeviceId); err != nil {
		return h.RespondWithError(c, err)
	}
	return h.RespondWithData(c, true)
}

// HandleDisconnectDLNADevice
//
//	@summary disconnects from the current DLNA media renderer.
//	@route /api/v1/cast/dlna/disconnect [POST]
//	@returns bool
func (h *Handler) HandleDisconnectDLNADevice(c echo.Context) error {
	dlna.Disconnect()
	return h.RespondWithData(c, true)
}

// HandleLoadMediaOnDLNADevice
//
//	@summary sends a media URL to the connected DLNA media renderer.
//	@route /api/v1/cast/dlna/load [POST]
//	@returns bool
func (h *Handler) HandleLoadMediaOnDLNADevice(c echo.Context) error {
	type body struct {
		MediaUrl string `json:"mediaUrl"`
		Title    string `json:"title"`
		MimeType string `json:"mimeType"`
	}
	var b body
	if err := c.Bind(&b); err != nil {
		return h.RespondWithError(c, err)
	}
	if b.MediaUrl == "" {
		return h.RespondWithError(c, errors.New("media URL is required"))
	}
	if err := dlna.LoadMedia(dlna.RewriteForLAN(b.MediaUrl), b.Title, b.MimeType); err != nil {
		return h.RespondWithError(c, err)
	}
	return h.RespondWithData(c, true)
}

// HandleControlDLNADevice
//
//	@summary controls playback on the connected DLNA media renderer.
//	@route /api/v1/cast/dlna/control [POST]
//	@returns bool
func (h *Handler) HandleControlDLNADevice(c echo.Context) error {
	type body struct {
		Action string `json:"action"`
		Value  int    `json:"value"`
	}
	var b body
	if err := c.Bind(&b); err != nil {
		return h.RespondWithError(c, err)
	}

	var err error
	switch b.Action {
	case "play":
		err = dlna.Play()
	case "pause":
		err = dlna.Pause()
	case "stop":
		err = dlna.Stop()
	case "seek":
		err = dlna.Seek(b.Value)
	case "volume":
		err = dlna.SetVolume(b.Value)
	case "mute":
		err = dlna.SetMuted(true)
	case "unmute":
		err = dlna.SetMuted(false)
	default:
		err = errors.New("unknown action")
	}
	if err != nil {
		return h.RespondWithError(c, err)
	}
	return h.RespondWithData(c, true)
}

// HandleGetDLNAStatus
//
//	@summary returns the status of the connected DLNA media renderer.
//	@route /api/v1/cast/dlna/status [GET]
//	@returns dlna.DLNAStatus
func (h *Handler) HandleGetDLNAStatus(c echo.Context) error {
	status, err := dlna.GetStatus()
	if err != nil {
		return h.RespondWithError(c, err)
	}
	return h.RespondWithData(c, status)
}
