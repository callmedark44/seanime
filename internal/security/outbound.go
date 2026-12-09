package security

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"seanime/internal/util/netproxy"
	"strings"
	"syscall"
	"time"
)

func ValidateOutboundUrl(rawURL string) error {
	if !IsStrict() {
		return nil
	}
	return ValidateOutboundUrlAlways(rawURL)
}

// ValidateOutboundUrlAlways applies the private-network check regardless of security mode.
// Use it for endpoints that must never reach internal services, such as marketplace URLs.
func ValidateOutboundUrlAlways(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return err
	}

	host := strings.TrimSpace(parsed.Hostname())
	if host == "" {
		return fmt.Errorf("missing host")
	}

	if strings.EqualFold(host, "localhost") {
		return fmt.Errorf("private network access denied: host '%s' resolves to localhost", host)
	}

	if addr, err := netip.ParseAddr(host); err == nil {
		if isPrivateNetworkAddr(addr) {
			return fmt.Errorf("private network access denied: host '%s' is not reachable from strict mode", host)
		}
		return nil
	}

	// A proxy resolves hostnames remotely, so local fake-IP DNS must not block outbound URLs.
	if proxy, _ := netproxy.Func(&http.Request{URL: parsed}); proxy != nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		// Fail closed: a host we cannot resolve must not be treated as safe.
		return fmt.Errorf("private network access denied: could not resolve host '%s': %w", host, err)
	}

	for _, addr := range addrs {
		if isPrivateNetworkAddr(addr) {
			return fmt.Errorf("private network access denied: host '%s' resolves to a private address", host)
		}
	}

	return nil
}

// SafeDialControl rejects connections to private addresses at connect time.
// ValidateOutboundUrl resolves the host before the HTTP client connects, which
// leaves a DNS-rebinding window; this Control hook sees the address that is
// actually dialed, closing it. The configured proxy endpoint is always allowed.
func SafeDialControl(network, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	if !isPrivateNetworkAddr(addr) {
		return nil
	}
	// Private addresses are only forbidden in strict mode (same policy as ValidateOutboundUrl),
	// so LAN media sources keep working by default.
	if !IsStrict() {
		return nil
	}
	if netproxy.IsProxyEndpoint(address) {
		return nil
	}
	return fmt.Errorf("private network access denied: %s", address)
}

// SafeDialer returns a dialer that refuses private addresses at connect time.
func SafeDialer() *net.Dialer {
	return &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   SafeDialControl,
	}
}

// SafeDialContext can be passed to req's SetDial.
func SafeDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return SafeDialer().DialContext(ctx, network, address)
}

// SafeDialControlAlways rejects private addresses at connect time regardless of
// security mode. Use it for clients whose URLs are already restricted by
// ValidateOutboundUrlAlways (media/image proxies): allowing private addresses at
// dial time would reopen the DNS-rebinding window the pre-connect check leaves.
func SafeDialControlAlways(network, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	if !isPrivateNetworkAddr(addr) || netproxy.IsProxyEndpoint(address) {
		return nil
	}
	return fmt.Errorf("private network access denied: %s", address)
}

// SafeDialContextAlways is SafeDialContext with the private-address check always enforced.
func SafeDialContextAlways(ctx context.Context, network, address string) (net.Conn, error) {
	dialer := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   SafeDialControlAlways,
	}
	return dialer.DialContext(ctx, network, address)
}

func isPrivateNetworkAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	return addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified()
}
