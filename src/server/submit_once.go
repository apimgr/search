package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
)

const submitOnceRetention = 5 * time.Second

type submitOnceResult struct {
	status int
	header http.Header
	body   []byte
}

type submitOnceEntry struct {
	done      chan struct{}
	result    submitOnceResult
	expiresAt time.Time
}

type submitOnceWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func newSubmitOnceWriter() *submitOnceWriter {
	return &submitOnceWriter{header: make(http.Header)}
}

func (w *submitOnceWriter) Header() http.Header { return w.header }

func (w *submitOnceWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *submitOnceWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.body.Write(body)
}

func (w *submitOnceWriter) result() submitOnceResult {
	status := w.status
	if status == 0 {
		status = http.StatusOK
	}
	return submitOnceResult{status: status, header: w.header.Clone(), body: append([]byte(nil), w.body.Bytes()...)}
}

func (s *Server) submitOnce(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !isHTMLFormRequest(r) {
			next.ServeHTTP(w, r)
			return
		}
		bodyHash, ok := r.Context().Value(normalizedFormBodyDigestKey{}).([]byte)
		if !ok || len(bodyHash) != sha256.Size {
			if r.URL.Path == "/server/contact" {
				r.Body = http.MaxBytesReader(w, r.Body, maxContactBodyBytes)
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				var maxBytesError *http.MaxBytesError
				if errors.As(err, &maxBytesError) {
					localizedTextHTTPError(w, r, http.StatusRequestEntityTooLarge, "errors.request_too_large")
				} else {
					localizedTextHTTPError(w, r, http.StatusBadRequest, "errors.validation_failed")
				}
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			hash := sha256.Sum256(body)
			bodyHash = hash[:]
		}
		var normalizedBodyHash [sha256.Size]byte
		copy(normalizedBodyHash[:], bodyHash)

		key := s.submitOnceKey(r, normalizedBodyHash)
		entry, duplicate := s.claimSubmitOnce(key)
		if duplicate {
			select {
			case <-entry.done:
				s.writeSubmitOnceResult(w, entry.result)
			case <-r.Context().Done():
			}
			return
		}

		capture := newSubmitOnceWriter()
		defer func() {
			if recovered := recover(); recovered != nil {
				result := submitOnceResult{status: http.StatusInternalServerError, header: make(http.Header), body: []byte("Internal Server Error\n")}
				s.completeSubmitOnce(key, entry, result)
				s.writeSubmitOnceResult(w, result)
				panic(recovered)
			}
			result := capture.result()
			s.completeSubmitOnce(key, entry, result)
			s.writeSubmitOnceResult(w, result)
		}()
		next.ServeHTTP(capture, r)
	})
}

func isHTMLFormRequest(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && (mediaType == "application/x-www-form-urlencoded" || mediaType == "multipart/form-data")
}

func (s *Server) submitOnceKey(r *http.Request, bodyHash [sha256.Size]byte) string {
	identity := "ip:" + getClientIPSimple(r)
	if ownerToken := ownerTokenForCSRF(r); ownerToken != "" {
		identity = "owner:" + ownerToken
	} else {
		cookieName := "csrf_token"
		if s != nil && s.csrf != nil && s.csrf.config != nil {
			if configured := strings.TrimSpace(s.csrf.config.Server.Security.CSRF.CookieName); configured != "" {
				cookieName = configured
			}
		}
		if cookie, err := r.Cookie(cookieName); err == nil && cookie.Value != "" {
			identity = "session:" + cookie.Value
		}
	}
	keyHash := sha256.Sum256([]byte(identity + "\x00" + r.Method + "\x00" + r.URL.Path + "\x00" + hex.EncodeToString(bodyHash[:])))
	return hex.EncodeToString(keyHash[:])
}

func (s *Server) claimSubmitOnce(key string) (*submitOnceEntry, bool) {
	s.submitOnceMu.Lock()
	defer s.submitOnceMu.Unlock()
	if s.submitOnceEntries == nil {
		s.submitOnceEntries = make(map[string]*submitOnceEntry)
	}
	now := time.Now()
	for existingKey, entry := range s.submitOnceEntries {
		if !entry.expiresAt.IsZero() && !now.Before(entry.expiresAt) {
			delete(s.submitOnceEntries, existingKey)
		}
	}
	if entry, ok := s.submitOnceEntries[key]; ok {
		return entry, true
	}
	entry := &submitOnceEntry{done: make(chan struct{})}
	s.submitOnceEntries[key] = entry
	return entry, false
}

func (s *Server) completeSubmitOnce(key string, entry *submitOnceEntry, result submitOnceResult) {
	s.submitOnceMu.Lock()
	entry.result = result
	entry.expiresAt = time.Now().Add(submitOnceRetention)
	close(entry.done)
	s.submitOnceMu.Unlock()
	time.AfterFunc(submitOnceRetention, func() {
		s.submitOnceMu.Lock()
		if s.submitOnceEntries[key] == entry {
			delete(s.submitOnceEntries, key)
		}
		s.submitOnceMu.Unlock()
	})
}

func (s *Server) writeSubmitOnceResult(w http.ResponseWriter, result submitOnceResult) {
	for name, values := range result.header {
		for _, value := range values {
			w.Header().Add(name, value)
		}
	}
	w.WriteHeader(result.status)
	_, _ = w.Write(result.body)
}
