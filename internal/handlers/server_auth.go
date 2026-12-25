package handlers

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
)

// HandleServerLogin exchanges the server password for a random API token.
// The password itself (and its stored hash) is never a usable credential.
func (h *Handler) HandleServerLogin(c echo.Context) error {
	if h.App.Config.Server.Password == "" {
		return h.RespondWithData(c, map[string]string{"token": ""})
	}
	authKey := authFailureRateLimitKey(c.Request())
	if !authFailureRateLimits.allow(authKey, maxAuthFailuresPerWindow, authFailureWindow) {
		return h.RespondWithStatusError(c, http.StatusTooManyRequests, errTooManyAuthenticationAttempts)
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := c.Bind(&body); err != nil || body.Password == "" {
		return h.RespondWithStatusError(c, http.StatusBadRequest, errors.New("password required"))
	}
	if !h.App.VerifyServerPassword(body.Password) {
		return h.RespondWithStatusError(c, http.StatusUnauthorized, errors.New("UNAUTHENTICATED"))
	}
	authFailureRateLimits.reset(authKey)
	token, err := h.App.IssueAPIToken()
	if err != nil {
		return h.RespondWithStatusError(c, http.StatusInternalServerError, err)
	}
	h.setImageProxyCookie(c)
	return h.RespondWithData(c, map[string]string{"token": token})
}

// HandleMintScopedToken mints a scoped endpoint token for an authenticated
// client (streams, downloads, image proxy). Previously the frontend signed
// these itself with the password hash; the signing secret now never leaves
// the server.
func (h *Handler) HandleMintScopedToken(c echo.Context) error {
	var body struct {
		Endpoint string `json:"endpoint"`
		URL      string `json:"url"`
	}
	if err := c.Bind(&body); err != nil || body.Endpoint == "" {
		return h.RespondWithStatusError(c, http.StatusBadRequest, errors.New("endpoint required"))
	}
	if !isScopedTokenEndpoint(body.Endpoint) || strings.Contains(body.Endpoint, "..") {
		return h.RespondWithStatusError(c, http.StatusForbidden, errors.New("endpoint not allowed for scoped tokens"))
	}
	auth := h.App.GetServerHMACAuth()
	var token string
	var err error
	if body.Endpoint == "/api/v1/image-proxy" {
		// Short-lived, and bound to the target URL when one is given.
		if body.URL != "" {
			token, err = auth.GenerateBoundToken(body.Endpoint, body.URL, 10*time.Minute)
		} else {
			token, err = auth.GenerateTokenWithTTL(body.Endpoint, 10*time.Minute)
		}
	} else {
		token, err = auth.GenerateToken(body.Endpoint)
	}
	if err != nil {
		return h.RespondWithStatusError(c, http.StatusInternalServerError, err)
	}
	return h.RespondWithData(c, map[string]string{"token": token})
}

const imageProxyCookieName = "seanime_image_proxy"

// setImageProxyCookie gives the browser a short-lived, HttpOnly scoped
// token for <img> cover loads, so no token needs to live in image URLs.
// Refreshed on login and on authenticated /status calls.
func (h *Handler) setImageProxyCookie(c echo.Context) {
	token, err := h.App.GetServerHMACAuth().GenerateTokenWithTTL("/api/v1/image-proxy", 30*time.Minute)
	if err != nil {
		return
	}
	c.SetCookie(&http.Cookie{
		Name:     imageProxyCookieName,
		Value:    token,
		Path:     "/api/v1/image-proxy",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   requestUsesTrustedHTTPS(c.Request()),
		MaxAge:   int((30 * time.Minute).Seconds()),
	})
}
