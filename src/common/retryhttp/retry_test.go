package retryhttp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"time"
)

type retryTestTransport func(*http.Request) (*http.Response, error)

func (transport retryTestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

type retryTestBody struct {
	io.Reader
	closed bool
}

func (body *retryTestBody) Close() error {
	body.closed = true
	return nil
}

func TestRetryTransportRetriesTransientGETAndClosesIntermediateResponse(t *testing.T) {
	requests := 0
	intermediateBody := &retryTestBody{Reader: strings.NewReader("temporary")}
	var waits []time.Duration
	transport := RetryTransport{
		Base: retryTestTransport(func(request *http.Request) (*http.Response, error) {
			requests++
			if request.Method != http.MethodGet {
				t.Fatalf("method = %s, want GET", request.Method)
			}
			if requests == 1 {
				return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: intermediateBody}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok"))}, nil
		}),
		Sleep: func(_ context.Context, delay time.Duration) error {
			waits = append(waits, delay)
			return nil
		},
	}
	request, err := http.NewRequest(http.MethodGet, "https://example.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatalf("RoundTrip() error = %v", err)
	}
	if response.StatusCode != http.StatusOK || requests != 2 || !intermediateBody.closed {
		t.Fatalf("response=%v requests=%d intermediate_closed=%v", response.StatusCode, requests, intermediateBody.closed)
	}
	if len(waits) != 1 || waits[0] != time.Second {
		t.Fatalf("waits = %v, want [1s]", waits)
	}
}

func TestRetryTransportRetries408And429HonoringRetryAfter(t *testing.T) {
	for _, status := range []int{http.StatusRequestTimeout, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			requests := 0
			var waits []time.Duration
			transport := RetryTransport{
				Base: retryTestTransport(func(*http.Request) (*http.Response, error) {
					requests++
					if requests == 1 {
						return &http.Response{
							StatusCode: status,
							Header:     http.Header{"Retry-After": []string{"7"}},
							Body:       io.NopCloser(strings.NewReader("retry")),
						}, nil
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok"))}, nil
				}),
				Sleep: func(_ context.Context, delay time.Duration) error {
					waits = append(waits, delay)
					return nil
				},
			}
			request, err := http.NewRequest(http.MethodGet, "https://example.test", nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := transport.RoundTrip(request)
			if err != nil {
				t.Fatalf("RoundTrip() error = %v", err)
			}
			if response.StatusCode != http.StatusOK || requests != 2 {
				t.Fatalf("status=%d requests=%d, want 200 and 2 attempts", response.StatusCode, requests)
			}
			if len(waits) != 1 || waits[0] != 7*time.Second {
				t.Fatalf("waits = %v, want [7s]", waits)
			}
		})
	}
}

func TestParseRetryAfterSupportsHTTPDateAndCapsDelay(t *testing.T) {
	now := time.Date(2026, time.December, 7, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name  string
		value string
		want  time.Duration
		ok    bool
	}{
		{name: "delta seconds", value: "5", want: 5 * time.Second, ok: true},
		{name: "long delay capped", value: "999999999999999999999999", want: 30 * time.Second, ok: true},
		{name: "HTTP date", value: "Mon, 07 Dec 2026 12:00:10 GMT", want: 10 * time.Second, ok: true},
		{name: "past HTTP date", value: "Mon, 07 Dec 2026 11:59:00 GMT", want: 0, ok: true},
		{name: "invalid", value: "later", ok: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := parseRetryAfter(test.value, now)
			if got != test.want || ok != test.ok {
				t.Fatalf("parseRetryAfter(%q) = (%s, %v), want (%s, %v)", test.value, got, ok, test.want, test.ok)
			}
		})
	}
}

func TestRetryTransportUsesExactBoundedBackoffForNetworkFailures(t *testing.T) {
	requests := 0
	var waits []time.Duration
	transport := RetryTransport{
		Base: retryTestTransport(func(*http.Request) (*http.Response, error) {
			requests++
			if requests < len(retryDelays) {
				return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok"))}, nil
		}),
		Sleep: func(_ context.Context, delay time.Duration) error {
			waits = append(waits, delay)
			return nil
		},
	}
	request, err := http.NewRequest(http.MethodGet, "https://example.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatalf("RoundTrip() error = %v", err)
	}
	if response.StatusCode != http.StatusOK || requests != 5 {
		t.Fatalf("status=%d requests=%d, want 200 and 5 attempts", response.StatusCode, requests)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}
	if len(waits) != len(want) {
		t.Fatalf("waits = %v, want %v", waits, want)
	}
	for index := range want {
		if waits[index] != want[index] {
			t.Fatalf("waits = %v, want %v", waits, want)
		}
	}
}

func TestRetryTransportDoesNotRetryClientErrorsOrNonGETMethods(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		requests := 0
		transport := RetryTransport{Base: retryTestTransport(func(*http.Request) (*http.Response, error) {
			requests++
			return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader("bad request"))}, nil
		}), Sleep: func(context.Context, time.Duration) error {
			t.Fatal("unexpected retry wait")
			return nil
		}}
		request, err := http.NewRequest(method, "https://example.test", nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := transport.RoundTrip(request)
		if err != nil {
			t.Fatalf("RoundTrip(%s) error = %v", method, err)
		}
		if response.StatusCode != http.StatusBadRequest || requests != 1 {
			t.Fatalf("method=%s status=%d requests=%d, want one 400 response", method, response.StatusCode, requests)
		}
	}
}

func TestRetryTransportStopsWhenContextIsCanceledDuringBackoff(t *testing.T) {
	requests := 0
	ctx, cancel := context.WithCancel(context.Background())
	transport := RetryTransport{
		Base: retryTestTransport(func(*http.Request) (*http.Response, error) {
			requests++
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
		}),
		Sleep: func(ctx context.Context, _ time.Duration) error {
			cancel()
			<-ctx.Done()
			return ctx.Err()
		},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := transport.RoundTrip(request); !errors.Is(err, context.Canceled) {
		t.Fatalf("RoundTrip() error = %v, want context.Canceled", err)
	}
	if requests != 1 {
		t.Fatalf("requests = %d, want 1", requests)
	}
}
