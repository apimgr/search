package server

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/apimgr/search/src/common/timing"
	"github.com/apimgr/search/src/mode"
)

type serverTimingWriter struct {
	http.ResponseWriter
	tracker *timing.Tracker
	started time.Time
	minimum time.Duration
	debug   bool
	wrote   bool
}

func (writer *serverTimingWriter) emit() {
	if writer.wrote {
		return
	}
	if remaining := writer.minimum - time.Since(writer.started); remaining > 0 {
		time.Sleep(remaining)
	}
	writer.wrote = true
	if !writer.debug {
		writer.Header().Del("Server-Timing")
		return
	}
	databaseDuration, renderDuration := writer.tracker.Durations()
	writer.Header().Set("Server-Timing", fmt.Sprintf("db;dur=%.1f, render;dur=%.1f, total;dur=%.1f",
		float64(databaseDuration)/float64(time.Millisecond),
		float64(renderDuration)/float64(time.Millisecond),
		float64(time.Since(writer.started))/float64(time.Millisecond)))
}

func (writer *serverTimingWriter) WriteHeader(status int) {
	writer.emit()
	writer.ResponseWriter.WriteHeader(status)
}

func (writer *serverTimingWriter) Write(body []byte) (int, error) {
	writer.emit()
	return writer.ResponseWriter.Write(body)
}

func (writer *serverTimingWriter) Flush() {
	writer.emit()
	if flusher, ok := writer.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (writer *serverTimingWriter) FlushError() error {
	writer.emit()
	if flusher, ok := writer.ResponseWriter.(interface{ FlushError() error }); ok {
		return flusher.FlushError()
	}
	if flusher, ok := writer.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
	return nil
}

func (writer *serverTimingWriter) Unwrap() http.ResponseWriter { return writer.ResponseWriter }

// ServerTiming emits request-local subsystem timings only in explicit debug mode.
func ServerTiming(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		started := time.Now()
		tracker := timing.NewTracker()
		request = request.WithContext(timing.WithTracker(request.Context(), tracker))
		debug := mode.IsDebugEnabled()
		wrapped := &serverTimingWriter{
			ResponseWriter: response,
			tracker: tracker,
			started: started,
			minimum: minimumResponseDuration(request),
			debug: debug,
		}
		if !debug {
			wrapped.Header().Del("Server-Timing")
		}
		defer func() {
			if !wrapped.wrote {
				wrapped.emit()
			}
		}()
		next.ServeHTTP(wrapped, request)
	})
}

func minimumResponseDuration(request *http.Request) time.Duration {
	switch request.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return 100 * time.Millisecond
	}
	path := request.URL.Path
	if request.Header.Get("Authorization") != "" || strings.HasSuffix(path, "/server/auth/check") ||
		strings.Contains(path, "/tokens/") || strings.HasPrefix(path, "/server/security/report/") ||
		strings.HasSuffix(path, "/server/contact") && request.URL.Query().Get("security_id") != "" {
		return 100 * time.Millisecond
	}
	if _, err := request.Cookie(ownerTokenCookie); err == nil {
		return 100 * time.Millisecond
	}
	return 0
}
