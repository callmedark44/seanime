package handlers

import (
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"seanime/internal/security"
	"strings"
)

type requestBoundaryView struct {
	host         string
	hostname     string
	port         string
	scheme       string
	clientIP     netip.Addr
	remoteIP     netip.Addr
	trustedProxy bool
}

// createRequestBoundaryView processes an HTTP request and returns a structure describing the request's host, IP, scheme, and related attributes.
func createRequestBoundaryView(req *http.Request) requestBoundaryView {
	view := requestBoundaryView{}
	if req == nil {
		return view
	}

	remoteIP, ok := parseIPToken(req.RemoteAddr)
	if ok {
		view.remoteIP = remoteIP
		view.clientIP = remoteIP
		view.trustedProxy = isTrustedProxyAddr(remoteIP)
	}

	host := strings.TrimSpace(req.Host)
	if view.trustedProxy {
		// The nearest proxy appends its values last, so the rightmost value is the
		// one we can trust; the leftmost one is client-supplied.
		if forwardedHost := lastForwardedValue(req.Header.Get("X-Forwarded-Host")); forwardedHost != "" {
			host = forwardedHost
		}
		if clientIP, ok := forwardedClientIP(req.Header.Get("X-Forwarded-For")); ok {
			view.clientIP = clientIP
		}
	}

	parsedHost, err := url.Parse("//" + host)
	if err == nil {
		view.host = host
		view.hostname = strings.ToLower(strings.TrimSpace(parsedHost.Hostname()))
		view.port = parsedHost.Port()
	} else {
		view.host = host
	}

	view.scheme = "http"
	if req.TLS != nil {
		view.scheme = "https"
	}
	if view.trustedProxy {
		// The leftmost value is the scheme the browser used; it only affects cookie flags.
		if forwardedProto := strings.ToLower(strings.TrimSpace(strings.SplitN(req.Header.Get("X-Forwarded-Proto"), ",", 2)[0])); forwardedProto == "http" || forwardedProto == "https" {
			view.scheme = forwardedProto
		}
	}

	return view
}

// forwardedClientIP returns the first address from the right that is not a trusted proxy.
func forwardedClientIP(raw string) (netip.Addr, bool) {
	parts := strings.Split(raw, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		addr, ok := parseIPToken(parts[i])
		if !ok {
			continue
		}
		if isTrustedProxyAddr(addr) {
			continue
		}
		return addr, true
	}
	return netip.Addr{}, false
}

// lastForwardedValue returns the rightmost non-empty value of a forwarded header.
func lastForwardedValue(raw string) string {
	parts := strings.Split(raw, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		if v := strings.TrimSpace(parts[i]); v != "" {
			return v
		}
	}
	return ""
}

func parseIPToken(raw string) (netip.Addr, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return netip.Addr{}, false
	}

	if strings.HasPrefix(raw, "[") {
		if host, _, err := net.SplitHostPort(raw); err == nil {
			raw = host
		}
	} else if strings.Count(raw, ":") == 1 {
		if host, _, err := net.SplitHostPort(raw); err == nil {
			raw = host
		}
	}

	addr, err := netip.ParseAddr(strings.Trim(raw, "[]"))
	if err != nil {
		return netip.Addr{}, false
	}

	return addr.Unmap(), true
}

func isTrustedProxyAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}

	for _, rawEntry := range security.GetTrustedProxies() {
		entry := strings.TrimSpace(rawEntry)
		if entry == "" {
			continue
		}

		if strings.Contains(entry, "/") {
			prefix, err := netip.ParsePrefix(entry)
			if err == nil && prefix.Contains(addr) {
				return true
			}
			continue
		}

		trustedAddr, err := netip.ParseAddr(entry)
		if err == nil && trustedAddr.Unmap() == addr {
			return true
		}
	}

	return false
}

func requestClientIP(req *http.Request) string {
	view := createRequestBoundaryView(req)
	if view.clientIP.IsValid() {
		return view.clientIP.String()
	}

	return strings.TrimSpace(req.RemoteAddr)
}

func requestUsesTrustedHTTPS(req *http.Request) bool {
	view := createRequestBoundaryView(req)
	if view.scheme == "https" {
		return true
	}

	externalURL := strings.TrimSpace(security.GetExternalURL())
	if externalURL == "" {
		return false
	}

	parsed, err := url.Parse(externalURL)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") {
		return false
	}

	if view.hostname == "" {
		return false
	}

	return strings.EqualFold(parsed.Hostname(), view.hostname)
}
