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
