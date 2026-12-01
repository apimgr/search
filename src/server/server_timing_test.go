package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/apimgr/search/src/common/timing"
	"github.com/apimgr/search/src/mode"
)

type timingCaptureWriter struct {
	header           http.Header
	status           int
	headerAtWrite    string
}

func (writer *timingCaptureWriter) Header() http.Header {
	if writer.header == nil {
		writer.header = make(http.Header)
	}
	return writer.header
}

func (writer *timingCaptureWriter) WriteHeader(status int) {
	writer.status = status
	writer.headerAtWrite = writer.Header().Get("Server-Timing")
}

func (writer *timingCaptureWriter) Write(body []byte) (int, error) {
	if writer.status == 0 {
		writer.WriteHeader(http.StatusOK)
	}
	return len(body), nil
}

func TestServerTimingDebugResponseIncludesRequestSpansBeforeBody(t *testing.T) {
	previousDebug := mode.IsDebugEnabled()
	mode.SetDebugEnabled(true)
	defer mode.SetDebugEnabled(previousDebug)

	handler := ServerTiming(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		timing.AddDatabase(request.Context(), 12*time.Millisecond)
		timing.AddRender(request.Context(), 3*time.Millisecond)
		writer.WriteHeader(http.StatusInternalServerError)
		_, _ = writer.Write([]byte("failed"))
	}))
	response := &timingCaptureWriter{}
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

	value := response.Header().Get("Server-Timing")
	if value == "" || value != response.headerAtWrite {
		t.Fatalf("Server-Timing was not available before response bytes: at-write=%q after=%q", response.headerAtWrite, value)
	}
	for _, span := range []string{"db;dur=12.0", "render;dur=3.0", "total;dur="} {
		if !strings.Contains(value, span) {
			t.Errorf("Server-Timing %q does not contain %q", value, span)
		}
	}
	if response.status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.status, http.StatusInternalServerError)
	}
}

func TestServerTimingIsAbsentOutsideDebugIncludingErrorResponses(t *testing.T) {
	previousDebug := mode.IsDebugEnabled()
	mode.SetDebugEnabled(false)
	defer mode.SetDebugEnabled(previousDebug)

	handler := ServerTiming(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Server-Timing", "secret;dur=99")
		http.Error(writer, "failed", http.StatusInternalServerError)
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if value := response.Header().Get("Server-Timing"); value != "" {
		t.Fatalf("production Server-Timing = %q, want absent", value)
	}
}

func TestServerTimingEmitsForEmptyResponsesAndDoesNotShareRequestSpans(t *testing.T) {
	previousDebug := mode.IsDebugEnabled()
	mode.SetDebugEnabled(true)
	defer mode.SetDebugEnabled(previousDebug)

	handler := ServerTiming(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/first" {
			timing.AddDatabase(request.Context(), 7*time.Millisecond)
		}
	}))
	first := httptest.NewRecorder()
	second := httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/first", nil))
	handler.ServeHTTP(second, httptest.NewRequest(http.MethodGet, "/second", nil))
	if value := first.Header().Get("Server-Timing"); !strings.Contains(value, "db;dur=7.0") {
		t.Fatalf("first response Server-Timing = %q, missing first request span", value)
	}
	if value := second.Header().Get("Server-Timing"); !strings.Contains(value, "db;dur=0.0") {
		t.Fatalf("second response Server-Timing = %q, inherited another request span", value)
	}
}

func TestServerTimingPadsWriteAndSensitiveResponses(t *testing.T) {
	previousDebug := mode.IsDebugEnabled()
	mode.SetDebugEnabled(false)
	defer mode.SetDebugEnabled(previousDebug)

	handler := ServerTiming(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusBadRequest)
	}))
	for _, request := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/api/v1/contact", nil),
		httptest.NewRequest(http.MethodGet, "/api/v1/server/auth/check", nil),
	} {
		response := httptest.NewRecorder()
		started := time.Now()
		handler.ServeHTTP(response, request)
		if elapsed := time.Since(started); elapsed < 100*time.Millisecond {
			t.Errorf("%s %s response took %s, want at least 100ms", request.Method, request.URL.Path, elapsed)
		}
	}
}
