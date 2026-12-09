package handlers

import (
	"net/url"
	"strings"
)

// rewriteSelfRequestURL replaces the origin of raw with internalURL only when raw belongs to the configured external origin.
func rewriteSelfRequestURL(raw, externalURL, internalURL string) string {
	externalURL = strings.TrimSpace(externalURL)
	internalURL = strings.TrimSpace(internalURL)
	if externalURL == "" || internalURL == "" {
		return raw
	}

	external, err := url.Parse(externalURL)
	if err != nil || external.Scheme == "" || external.Host == "" {
		return raw
	}
	target, err := url.Parse(raw)
	if err != nil || target.Scheme == "" || target.Host == "" {
		return raw
	}
	if !strings.EqualFold(target.Scheme, external.Scheme) || !strings.EqualFold(target.Host, external.Host) {
		return raw
	}

	internal, err := url.Parse(internalURL)
	if err != nil || internal.Scheme == "" || internal.Host == "" {
		return raw
	}

	target.Scheme = internal.Scheme
	target.Host = internal.Host
	target.Path = strings.TrimRight(internal.Path, "/") + target.Path
	return target.String()
}
