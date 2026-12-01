package retryhttp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"syscall"
	"time"
)

var retryDelays = [...]time.Duration{0, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}

const retryResponseDrainLimit = 64 << 10

// RetryTransport retries idempotent GET requests after transient network errors
// and HTTP 503 responses, using the bounded PART 9 backoff schedule.
type RetryTransport struct {
	Base  http.RoundTripper
	Sleep func(context.Context, time.Duration) error
}

// RetryingClient returns a copy of client whose GET requests use RetryTransport.
func RetryingClient(client *http.Client) *http.Client {
	if client == nil {
		client = &http.Client{}
	}
	copy := *client
	switch copy.Transport.(type) {
	case RetryTransport, *RetryTransport:
		return &copy
	}
	copy.Transport = RetryTransport{Base: copy.Transport}
	return &copy
}

// RoundTrip executes a request, retrying only GET requests with transient
// failures. Other methods pass through exactly once.
func (transport RetryTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request == nil {
		return nil, errors.New("retry transport received a nil request")
	}
	if request.Method != http.MethodGet {
		return transport.base().RoundTrip(request)
	}
	if request.Body != nil && request.GetBody == nil {
		return transport.base().RoundTrip(request)
	}
	sleeper := transport.Sleep
	if sleeper == nil {
		sleeper = sleepContext
	}
	var lastErr error
	for attempt, delay := range retryDelays {
		if request.Context().Err() != nil {
			return nil, request.Context().Err()
		}
		if attempt > 0 {
			if err := sleeper(request.Context(), delay); err != nil {
				return nil, err
			}
		}
		retryRequest := request.Clone(request.Context())
		if attempt > 0 && request.Body != nil {
			body, err := request.GetBody()
			if err != nil {
				return nil, err
			}
			retryRequest.Body = body
		}
		response, err := transport.base().RoundTrip(retryRequest)
		if err == nil && (response == nil || response.StatusCode != http.StatusServiceUnavailable) {
			return response, nil
		}
		if err == nil {
			if attempt == len(retryDelays)-1 {
				return response, nil
			}
			drainAndCloseRetryResponse(response)
			continue
		}
		lastErr = err
		if !retryableRequestError(request.Context(), err) || attempt == len(retryDelays)-1 {
			return response, err
		}
		if response != nil && response.Body != nil {
			drainAndCloseRetryResponse(response)
		}
	}
	return nil, lastErr
}

func (transport RetryTransport) base() http.RoundTripper {
	if transport.Base != nil {
		return transport.Base
	}
	return http.DefaultTransport
}

func retryableRequestError(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}
	var networkError net.Error
	return errors.As(err, &networkError)
}

func drainAndCloseRetryResponse(response *http.Response) {
	if response == nil || response.Body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, retryResponseDrainLimit))
	_ = response.Body.Close()
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
