package engine

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type recordingTorDialer struct {
	target string
	calls  atomic.Int64
}

func (d *recordingTorDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	d.calls.Add(1)
	return (&net.Dialer{}).DialContext(ctx, network, d.target)
}

func TestSharedSearchTransportSwitchesBetweenDirectTorAndFailClosed(t *testing.T) {
	outboundTorState.RLock()
	previousDialer := outboundTorState.dialer
	previousRequired := outboundTorState.required
	outboundTorState.RUnlock()
	defer SetTorOutboundDialer(previousDialer, previousRequired)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	SetTorOutboundDialer(nil, false)
	directClient := &http.Client{Transport: SharedTransport, Timeout: time.Second}
	response, err := directClient.Get(server.URL)
	if err != nil {
		t.Fatalf("direct request error = %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("direct response status = %d", response.StatusCode)
	}

	dialer := &recordingTorDialer{target: server.Listener.Addr().String()}
	SetTorOutboundDialer(dialer, true)
	torClient := &http.Client{Transport: SharedTransport, Timeout: time.Second}
	response, err = torClient.Get("http://engine.example/search?q=private")
	if err != nil {
		t.Fatalf("Tor-routed request error = %v", err)
	}
	_ = response.Body.Close()
	if dialer.calls.Load() != 1 {
		t.Fatalf("Tor dial calls = %d, want 1", dialer.calls.Load())
	}

	SetTorOutboundDialer(nil, true)
	response, err = torClient.Get("http://engine.example/search?q=private")
	if err == nil {
		_ = response.Body.Close()
		t.Fatal("request reached the clearnet while Tor routing was required")
	}
}
