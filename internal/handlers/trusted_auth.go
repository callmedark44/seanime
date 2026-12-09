package handlers

import (
	"net/http"
	"strings"
)

func (h *Handler) trustedAuthRequest(req *http.Request) bool {
	if h == nil || h.App == nil || h.App.Config == nil || req == nil {
		return false
	}
	header := strings.TrimSpace(h.App.Config.Server.TrustedAuthHeader)
	if header == "" {
		return false
	}
	if !createRequestBoundaryView(req).trustedProxy {
		return false
	}
	return strings.TrimSpace(req.Header.Get(header)) != ""
}
