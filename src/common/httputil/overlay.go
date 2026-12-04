package httputil

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
)

type overlayURLContextKey struct{}
type serverPortsContextKey struct{}
type serverBaseURLContextKey struct{}

type serverURLPorts struct {
	httpPort  int
	httpsPort int
}

// OverlayURL identifies a matched hidden-service request whose public origin
// must be resolved independently of reverse-proxy headers.
type OverlayURL struct {
	Kind string
	Host string
}

// WithOverlayURLContext marks requests whose Host exactly matches a configured
// runtime Tor or enabled I2P address. Matching always uses the incoming Host.
func WithOverlayURLContext(r *http.Request, torAddress, i2pAddress string, i2pEnabled bool) *http.Request {
	if r == nil {
		return nil
	}
	host := requestHostName(r.Host)
	if matchesRequestHost(host, torAddress) {
		return r.WithContext(context.WithValue(r.Context(), overlayURLContextKey{}, OverlayURL{Kind: "tor", Host: normalizedOverlayHost(torAddress)}))
	}
	if i2pEnabled && matchesRequestHost(host, i2pAddress) {
		return r.WithContext(context.WithValue(r.Context(), overlayURLContextKey{}, OverlayURL{Kind: "i2p", Host: normalizedOverlayHost(i2pAddress)}))
	}
	return r
}

// OverlayURLFromRequest returns the configured overlay origin attached by the
// server request bridge, when the raw Host matched that runtime address.
func OverlayURLFromRequest(r *http.Request) (OverlayURL, bool) {
	if r == nil {
		return OverlayURL{}, false
	}
	return OverlayURLFromContext(r.Context())
}

// OverlayURLFromContext returns a configured hidden-service origin carried by
// a request context.
func OverlayURLFromContext(ctx context.Context) (OverlayURL, bool) {
	if ctx == nil {
		return OverlayURL{}, false
	}
	overlay, ok := ctx.Value(overlayURLContextKey{}).(OverlayURL)
	return overlay, ok && overlay.Host != "" && (overlay.Kind == "tor" || overlay.Kind == "i2p")
}

// WithServerURLPorts records the server's actual listeners for URL resolution
// when a request host does not include a port.
func WithServerURLPorts(r *http.Request, httpPort, httpsPort int) *http.Request {
	if r == nil {
		return nil
	}
	return r.WithContext(context.WithValue(r.Context(), serverPortsContextKey{}, serverURLPorts{httpPort: httpPort, httpsPort: httpsPort}))
}

// WithServerBaseURLContext adds the configured route prefix to URL resolution.
func WithServerBaseURLContext(r *http.Request, baseURL string) *http.Request {
	if r == nil {
		return nil
	}
	return r.WithContext(context.WithValue(r.Context(), serverBaseURLContextKey{}, baseURL))
}

func serverBaseURLFromRequest(r *http.Request) (string, bool) {
	if r == nil {
		return "", false
	}
	baseURL, ok := r.Context().Value(serverBaseURLContextKey{}).(string)
	return baseURL, ok
}

func serverPortFromRequest(r *http.Request, proto string) string {
	if r == nil {
		return ""
	}
	ports, ok := r.Context().Value(serverPortsContextKey{}).(serverURLPorts)
	if !ok {
		return ""
	}
	if proto == "https" && ports.httpsPort > 0 {
		return strconv.Itoa(ports.httpsPort)
	}
	if proto == "http" && ports.httpPort > 0 {
		return strconv.Itoa(ports.httpPort)
	}
	return ""
}

func matchesRequestHost(host, address string) bool {
	return host != "" && host == normalizedOverlayHost(address)
}

func normalizedOverlayHost(address string) string {
	return strings.TrimSuffix(strings.Trim(strings.ToLower(strings.TrimSpace(address)), "[]"), ".")
}

func requestHostName(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return normalizedOverlayHost(host)
}
