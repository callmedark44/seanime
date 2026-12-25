package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
)

// scopedTokenEndpoints are the only paths a scoped HMAC token (query
// parameter) may authenticate. Even a leaked HMAC secret cannot mint a
// token for the rest of the API.
var scopedTokenEndpoints = []string{
	"/api/v1/image-proxy",
	"/api/v1/mediastream/",
	"/api/v1/directstream/",
	"/api/v1/manga/local-page",
	"/api/v1/nakama/stream",
	"/api/v1/proxy",
	"/manga-downloads",
}

func isScopedTokenEndpoint(path string) bool {
	for _, prefix := range scopedTokenEndpoints {
		if path == prefix || strings.HasPrefix(path, strings.TrimSuffix(prefix, "/")+"/") {
			return true
		}
	}
	return false
}

func (h *Handler) OptionalAuthMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		req := c.Request()
		if h.trustedAuthRequest(req) {
			c.Set("trustedAuth", true)
			return next(c)
		}

		if h.App.Config.Server.Password == "" {
			return next(c)
		}

		authKey := authFailureRateLimitKey(req)

		path := req.URL.Path
		apiToken := req.Header.Get("X-Seanime-Token")

		// Allow the following paths to be accessed by anyone
		if path == "/api/v1/status" || // public but restricted
			path == "/api/v1/server-auth/login" || // password -> API token (rate-limited in the handler)
			path == "/events" { // for server events (auth handled by websocket handler)

			if path == "/api/v1/status" {
				// allow status requests by all clients but mark as unauthenticated
				if !h.App.VerifyAPIToken(apiToken) {
					c.Set("unauthenticated", true)
				} else {
					h.setImageProxyCookie(c)
				}
			}

			return next(c)
		}

		if h.App.VerifyAPIToken(apiToken) {
			authFailureRateLimits.reset(authKey)
			return next(c)
		}

		// Check scoped HMAC token in query parameter (allowlisted paths only;
		// image-proxy tokens may be bound to the target URL)
		token := req.URL.Query().Get("token")
		if token == "" && path == "/api/v1/image-proxy" {
			if cookie, err := req.Cookie(imageProxyCookieName); err == nil {
				token = cookie.Value
			}
		}
		if token != "" && isScopedTokenEndpoint(path) {
			hmacAuth := h.App.GetServerHMACAuth()
			_, err := hmacAuth.ValidateBoundToken(token, path, req.URL.Query().Get("url"))
			if err == nil {
				authFailureRateLimits.reset(authKey)
				return next(c)
			} else {
				h.App.Logger.Debug().Err(err).Str("path", path).Msg("server auth: HMAC token validation failed")
			}
		}

		// OPDS readers commonly only support HTTP Basic auth
		if strings.HasPrefix(path, "/api/v1/opds") {
			if _, password, ok := req.BasicAuth(); ok {
				if h.App.VerifyServerPassword(password) {
					authFailureRateLimits.reset(authKey)
					return next(c)
				}
			}
		}

		// Handle Nakama client connections
		if h.App.Settings.GetNakama().Enabled && h.App.Settings.GetNakama().IsHost {
			// Verify the Nakama host password in the client request
			nakamaPasswordHeader := req.Header.Get("X-Seanime-Nakama-Token")

			// Allow WebSocket connections for peer-to-host communication
			if path == "/api/v1/nakama/ws" {
				if nakamaPasswordHeader == h.App.Settings.GetNakama().HostPassword {
					authFailureRateLimits.reset(authKey)
					c.Response().Header().Set("X-Seanime-Nakama-Is-Client", "true")
					return next(c)
				}
			}

			// Only allow the following paths to be accessed by Nakama clients
			if strings.HasPrefix(path, "/api/v1/nakama/host/") {
				if nakamaPasswordHeader == h.App.Settings.GetNakama().HostPassword {
					authFailureRateLimits.reset(authKey)
					c.Response().Header().Set("X-Seanime-Nakama-Is-Client", "true")
					return next(c)
				}
			}
		}

		if !authFailureRateLimits.allow(authKey, maxAuthFailuresPerWindow, authFailureWindow) {
			return h.RespondWithStatusError(c, http.StatusTooManyRequests, errTooManyAuthenticationAttempts)
		}

		return h.RespondWithStatusError(c, http.StatusUnauthorized, errors.New("UNAUTHENTICATED"))
	}
}
