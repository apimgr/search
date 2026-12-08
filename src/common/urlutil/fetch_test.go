package urlutil

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func TestNewPublicHTTPSClientPinsValidatedRedirectAddress(t *testing.T) {
	client := newPublicHTTPSClient(time.Second, func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
	})
	request := &http.Request{URL: &url.URL{Scheme: "https", Host: "feed.example", Path: "/next"}}
	if err := client.CheckRedirect(request, []*http.Request{{}}); err != nil {
		t.Fatalf("CheckRedirect() error = %v", err)
	}
	pinned, ok := request.Context().Value(pinnedAddressesKey{}).(pinnedAddresses)
	if !ok || pinned.host != "feed.example" || len(pinned.ips) != 1 || pinned.ips[0].String() != "93.184.216.34" {
		t.Fatalf("redirect pins = %#v, want validated public address", pinned)
	}
}

func TestNewPublicWebClientAllowsHTTPAndPinsValidatedRedirects(t *testing.T) {
	client := newPublicClient(time.Second, func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
	}, "http", "https")
	for _, scheme := range []string{"http", "https"} {
		request := &http.Request{URL: &url.URL{Scheme: scheme, Host: "feed.example", Path: "/next"}}
		if err := client.CheckRedirect(request, []*http.Request{{}}); err != nil {
			t.Fatalf("CheckRedirect(%s) error = %v", scheme, err)
		}
		pinned, ok := request.Context().Value(pinnedAddressesKey{}).(pinnedAddresses)
		if !ok || pinned.host != "feed.example" || len(pinned.ips) != 1 || pinned.ips[0].String() != "93.184.216.34" {
			t.Fatalf("CheckRedirect(%s) pins = %#v, want validated public address", scheme, pinned)
		}
	}
}

func TestNewPublicWebClientPinsInitialHTTPRequest(t *testing.T) {
	client := newPublicClient(time.Second, func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
	}, "http", "https")
	transport := client.Transport.(*publicRoundTripper)
	var dialAddress string
	transport.dial = func(_ context.Context, _, address string) (net.Conn, error) {
		dialAddress = address
		return nil, errors.New("stop before network access")
	}
	request := &http.Request{URL: &url.URL{Scheme: "http", Host: "feed.example", Path: "/short"}, Header: make(http.Header)}
	if _, err := transport.RoundTrip(request); err == nil {
		t.Fatal("RoundTrip() unexpectedly reached the network")
	}
	if dialAddress != "93.184.216.34:80" {
		t.Fatalf("HTTP dial address = %q, want pinned IP with port 80", dialAddress)
	}
}

func TestNewPublicWebClientRejectsUnsafeRedirectTargets(t *testing.T) {
	client := newPublicClient(time.Second, func(_ context.Context, host string) ([]net.IPAddr, error) {
		if host == "private.example" {
			return []net.IPAddr{{IP: net.ParseIP("10.0.0.8")}}, nil
		}
		return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
	}, "http", "https")
	for _, target := range []*url.URL{
		{Scheme: "http", Host: "private.example"},
		{Scheme: "ftp", Host: "feed.example"},
		{Scheme: "http", Host: "feed.example", User: url.UserPassword("user", "pass")},
		{Scheme: "http", Host: "feed.example", Fragment: "section"},
	} {
		request := &http.Request{URL: target}
		if err := client.CheckRedirect(request, []*http.Request{{}}); err == nil {
			t.Errorf("CheckRedirect(%s) accepted unsafe target %q", target.Scheme, target)
		}
	}
}

func TestPublicRoundTripperDialsOnlyThePinnedAddress(t *testing.T) {
	var dialAddress string
	transport := &publicRoundTripper{
		dial: func(_ context.Context, _, address string) (net.Conn, error) {
			dialAddress = address
			return nil, errors.New("test dial")
		},
	}
	ctx := context.WithValue(context.Background(), pinnedAddressesKey{}, pinnedAddresses{
		host: "feed.example",
		ips:  []net.IP{net.ParseIP("93.184.216.34")},
	})
	_, _ = transport.dialContext(ctx, "tcp", "feed.example:443")
	if dialAddress != "93.184.216.34:443" {
		t.Fatalf("dial address = %q, want pinned IP with original port", dialAddress)
	}
}

func TestNewPublicHTTPSClientRejectsUnsafeURLsAndAddresses(t *testing.T) {
	client := newPublicHTTPSClient(time.Second, func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
	})
	credentialURL := "https://user:password" + "@" + "feed.example/list"
	for _, raw := range []string{
		"http://feed.example/list",
		credentialURL,
		"https://feed.example/list#fragment",
	} {
		t.Run(raw, func(t *testing.T) {
			parsed, err := url.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := client.Transport.RoundTrip(&http.Request{URL: parsed, Header: make(http.Header)}); err == nil {
				t.Fatal("RoundTrip() accepted a URL outside the public HTTPS contract")
			}
		})
	}
	for _, raw := range []string{"127.0.0.1", "10.1.2.3", "100.64.0.1", "169.254.169.254", "192.0.2.1", "::1", "fd00::1"} {
		if isPublicAddress(net.ParseIP(raw)) {
			t.Errorf("isPublicAddress(%q) = true", raw)
		}
	}
}

func TestNewPublicHTTPSClientRejectsMixedPublicAndPrivateDNSAnswers(t *testing.T) {
	client := newPublicHTTPSClient(time.Second, func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{
			{IP: net.ParseIP("93.184.216.34")},
			{IP: net.ParseIP("127.0.0.1")},
		}, nil
	})
	request := &http.Request{URL: &url.URL{Scheme: "https", Host: "mixed.example"}}
	if _, err := client.Transport.RoundTrip(request); err == nil {
		t.Fatal("RoundTrip() accepted mixed public and private DNS answers")
	}
}
