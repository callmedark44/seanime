package handlers

import (
	"net/http"
	"net/http/httptest"
	"seanime/internal/core"
	"seanime/internal/security"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTrustedAuthRequest(t *testing.T) {
	security.SetRequestBoundaryConfig([]string{"10.0.0.1"}, "")
	defer security.SetRequestBoundaryConfig(nil, "")

	app := &core.App{Config: &core.Config{}}
	app.Config.Server.TrustedAuthHeader = "X-Authentik-Username"
	h := &Handler{App: app}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	req.RemoteAddr = "10.0.0.1:1234"
	req.Header.Set("X-Authentik-Username", "alice")
	assert.True(t, h.trustedAuthRequest(req))

	req.RemoteAddr = "10.0.0.2:1234"
	assert.False(t, h.trustedAuthRequest(req))

	req.RemoteAddr = "10.0.0.1:1234"
	req.Header.Del("X-Authentik-Username")
	assert.False(t, h.trustedAuthRequest(req))

	app.Config.Server.TrustedAuthHeader = ""
	req.Header.Set("X-Authentik-Username", "alice")
	assert.False(t, h.trustedAuthRequest(req))
}
