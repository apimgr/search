package urlutil

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

type lookupFunc func(context.Context, string) ([]net.IPAddr, error)

type pinnedAddresses struct {
	host string
	ips  []net.IP
}

type pinnedAddressesKey struct{}

type publicRoundTripper struct {
	transport *http.Transport
	lookup    lookupFunc
	dial      func(context.Context, string, string) (net.Conn, error)
	schemes   map[string]struct{}
}

// NewPublicHTTPSClient returns an HTTPS-only client pinned to validated public IPs.
func NewPublicHTTPSClient(timeout time.Duration) *http.Client {
	return newPublicHTTPSClient(timeout, net.DefaultResolver.LookupIPAddr)
}

func newPublicHTTPSClient(timeout time.Duration, lookup lookupFunc) *http.Client {
	return newPublicClient(timeout, lookup, "https")
}

// NewPublicWebClient returns a client pinned to validated public IPs that permits HTTP and HTTPS.
func NewPublicWebClient(timeout time.Duration) *http.Client {
	return newPublicClient(timeout, net.DefaultResolver.LookupIPAddr, "http", "https")
}

func newPublicClient(timeout time.Duration, lookup lookupFunc, schemes ...string) *http.Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	if lookup == nil {
		lookup = net.DefaultResolver.LookupIPAddr
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	allowedSchemes := make(map[string]struct{}, len(schemes))
	for _, scheme := range schemes {
		allowedSchemes[strings.ToLower(scheme)] = struct{}{}
	}
	roundTripper := &publicRoundTripper{lookup: lookup, dial: dialer.DialContext, schemes: allowedSchemes}
	roundTripper.transport = &http.Transport{
		Proxy:                  nil,
		DialContext:            roundTripper.dialContext,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
		MaxResponseHeaderBytes: 1 << 20,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: roundTripper,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			addresses, err := roundTripper.resolvePublic(request.Context(), request.URL)
			if err != nil {
				return err
			}
			*request = *request.WithContext(context.WithValue(request.Context(), pinnedAddressesKey{}, pinnedAddresses{host: canonicalHost(request.URL.Hostname()), ips: addresses}))
			return nil
		},
	}
}

func (transport *publicRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	addresses, ok := request.Context().Value(pinnedAddressesKey{}).(pinnedAddresses)
	if !ok || addresses.host != canonicalHost(request.URL.Hostname()) {
		var err error
		addresses.ips, err = transport.resolvePublic(request.Context(), request.URL)
		if err != nil {
			return nil, err
		}
		addresses.host = canonicalHost(request.URL.Hostname())
		request = request.WithContext(context.WithValue(request.Context(), pinnedAddressesKey{}, addresses))
	}
	return transport.transport.RoundTrip(request)
}

func (transport *publicRoundTripper) resolvePublic(ctx context.Context, target *url.URL) ([]net.IP, error) {
	if target == nil || target.Hostname() == "" || target.User != nil || target.Fragment != "" {
		return nil, fmt.Errorf("URL must have a host and no credentials or fragment")
	}
	if _, ok := transport.schemes[strings.ToLower(target.Scheme)]; !ok {
		return nil, fmt.Errorf("URL scheme is not permitted")
	}
	host := canonicalHost(target.Hostname())
	var addresses []net.IPAddr
	if ip := net.ParseIP(host); ip != nil {
		addresses = []net.IPAddr{{IP: ip}}
	} else {
		resolved, err := transport.lookup(ctx, host)
		if err != nil {
			return nil, fmt.Errorf("URL host could not be resolved")
		}
		addresses = resolved
	}
	if len(addresses) == 0 {
		return nil, fmt.Errorf("URL host has no addresses")
	}
	validated := make([]net.IP, 0, len(addresses))
	for _, address := range addresses {
		ip := address.IP
		if !isPublicAddress(ip) {
			return nil, fmt.Errorf("URL host resolves to a non-public address")
		}
		if ipv4 := ip.To4(); ipv4 != nil {
			ip = ipv4
		} else {
			ip = ip.To16()
		}
		validated = append(validated, append(net.IP(nil), ip...))
	}
	return validated, nil
}

func (transport *publicRoundTripper) dialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	pinned, ok := ctx.Value(pinnedAddressesKey{}).(pinnedAddresses)
	if !ok || pinned.host != canonicalHost(host) || len(pinned.ips) == 0 {
		return nil, fmt.Errorf("connection has no validated address")
	}
	dial := transport.dial
	if dial == nil {
		dial = (&net.Dialer{Timeout: 5 * time.Second}).DialContext
	}
	for _, ip := range pinned.ips {
		connection, dialErr := dial(ctx, network, net.JoinHostPort(ip.String(), port))
		if dialErr == nil {
			return connection, nil
		}
		err = dialErr
	}
	return nil, fmt.Errorf("connection to validated address failed: %w", err)
}

func canonicalHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
}

func isPublicAddress(ip net.IP) bool {
	parsed, err := netip.ParseAddr(ip.String())
	if err != nil {
		return false
	}
	parsed = parsed.Unmap()
	if !parsed.IsGlobalUnicast() || parsed.IsPrivate() || parsed.IsLoopback() || parsed.IsLinkLocalUnicast() || parsed.IsLinkLocalMulticast() || parsed.IsMulticast() || parsed.IsUnspecified() {
		return false
	}
	for _, raw := range []string{
		"100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15",
		"198.51.100.0/24", "203.0.113.0/24", "2001:db8::/32", "169.254.0.0/16",
		"192.88.99.0/24", "224.0.0.0/4", "240.0.0.0/4", "255.255.255.255/32",
	} {
		if netip.MustParsePrefix(raw).Contains(parsed) {
			return false
		}
	}
	return true
}

var _ http.RoundTripper = (*publicRoundTripper)(nil)
