package netproxy

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
)

var (
	current     atomic.Pointer[url.URL]
	installOnce sync.Once
)

// Parse accepts "host:port", "http://host:port", "https://...", "socks5://...".
// It returns nil for an empty value.
func Parse(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, fmt.Errorf("unsupported proxy scheme %q (use http, https, socks5, or socks5h)", u.Scheme)
	}
	if u.Hostname() == "" {
		return nil, fmt.Errorf("proxy URL is missing a host")
	}
	return u, nil
}

// Set stores the app-wide proxy and makes it live for new requests.
// An empty value disables the app proxy and falls back to the system proxy.
func Set(raw string) error {
	u, err := Parse(raw)
	if err != nil {
		return err
	}
	current.Store(u)

	// Install the proxy hook once; Func reads the atomic value, so later Set calls
	// only need to store the URL instead of rewriting a live transport.
	installOnce.Do(func() {
		if t, ok := http.DefaultTransport.(*http.Transport); ok {
			t.Proxy = Func
			return
		}
		log.Printf("netproxy: http.DefaultTransport is not *http.Transport; proxy will not apply to clients using it")
	})
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		t.CloseIdleConnections()
	}
	return nil
}

// Func is the http.Transport Proxy function used by the app's HTTP clients.
func Func(req *http.Request) (*url.URL, error) {
	if req != nil && isLoopback(req.URL.Hostname()) {
		return nil, nil
	}
	if u := current.Load(); u != nil {
		return u, nil
	}
	return http.ProxyFromEnvironment(req)
}

// Endpoint returns the host:port of the proxy Func would use for a
// non-loopback request, or "" when no proxy is configured.
func Endpoint() string {
	if u := current.Load(); u != nil {
		return endpointOf(u)
	}
	req, _ := http.NewRequest(http.MethodGet, "https://example.com", nil)
	if u, err := http.ProxyFromEnvironment(req); err == nil && u != nil {
		return endpointOf(u)
	}
	return ""
}

func endpointOf(u *url.URL) string {
	port := u.Port()
	if port == "" {
		switch strings.ToLower(u.Scheme) {
		case "https":
			port = "443"
		case "socks5", "socks5h":
			port = "1080"
		default:
			port = "80"
		}
	}
	return net.JoinHostPort(u.Hostname(), port)
}

// IsProxyEndpoint reports whether address is the configured proxy's endpoint.
// It is used by connect-time SSRF guards, which must allow dialing the proxy
// itself while rejecting other private addresses.
func IsProxyEndpoint(address string) bool {
	ep := Endpoint()
	if ep == "" {
		return false
	}
	proxyHost, proxyPort, err := net.SplitHostPort(ep)
	if err != nil {
		return false
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || port != proxyPort {
		return false
	}
	if strings.EqualFold(proxyHost, host) {
		return true
	}
	// The proxy may be configured by name (e.g. localhost) but dialed by IP.
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if strings.EqualFold(proxyHost, "localhost") {
		return ip.IsLoopback()
	}
	addrs, err := net.LookupIP(proxyHost)
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if a.Equal(ip) {
			return true
		}
	}
	return false
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
