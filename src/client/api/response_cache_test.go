package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type memoryResponseCache struct {
	entries map[string][]byte
	clears  int
}

func (cache *memoryResponseCache) GetCLIResponseCache(key string) ([]byte, bool) {
	value, ok := cache.entries[key]
	return append([]byte(nil), value...), ok
}

func (cache *memoryResponseCache) StoreCLIResponseCache(key string, value []byte) {
	if cache.entries == nil {
		cache.entries = make(map[string][]byte)
	}
	cache.entries[key] = append([]byte(nil), value...)
}

func (cache *memoryResponseCache) StoreCLIResponseCacheWithTTL(key string, value []byte, ttl time.Duration) {
	cache.StoreCLIResponseCache(key, value)
}

func (cache *memoryResponseCache) Clear() {
	cache.clears++
	cache.entries = make(map[string][]byte)
}

func TestResponseCacheHitAndWriteInvalidation(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		requests++
		w.Header().Set("Cache-Control", "public, max-age=60")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer server.Close()

	cache := &memoryResponseCache{}
	client := NewClient(server.URL, "", 5)
	client.SetResponseCache(cache)
	read := func(method string) {
		t.Helper()
		response, err := client.doRequest(method, "/api/v1/search?q=public", nil)
		if err != nil {
			t.Fatalf("doRequest(%s) error = %v", method, err)
		}
		if _, err := io.ReadAll(response.Body); err != nil {
			t.Fatalf("read response body: %v", err)
		}
		response.Body.Close()
	}

	read(http.MethodGet)
	read(http.MethodGet)
	if requests != 1 {
		t.Fatalf("GET requests = %d, want one network request", requests)
	}
	read(http.MethodPost)
	if cache.clears != 1 {
		t.Fatalf("cache clears = %d, want one after successful write", cache.clears)
	}
	read(http.MethodGet)
	if requests != 3 {
		t.Fatalf("GET/POST/GET network requests = %d, want 3", requests)
	}
}

func TestResponseCacheRejectsPrivateResponsesAndRequests(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/search?q=test", nil)
	response := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Cache-Control": []string{"public, max-age=60"}}}
	if !cacheablePublicResponse(request, response) {
		t.Fatal("public 200 response should be cacheable")
	}
	response.Header.Set("Set-Cookie", "owner=secret")
	if cacheablePublicResponse(request, response) {
		t.Fatal("response setting a cookie must not be cached")
	}
	response.Header.Del("Set-Cookie")
	response.Header.Set("Cache-Control", "public, no-store")
	if cacheablePublicResponse(request, response) {
		t.Fatal("no-store response must not be cached")
	}
	response.Header.Set("Cache-Control", "public")
	request.Header.Set("Authorization", "Bearer token")
	if cacheablePublicResponse(request, response) {
		t.Fatal("authenticated request must not be cached")
	}
	request.Header.Del("Authorization")
	request.Header.Set("Cookie", "owner=secret")
	if cacheablePublicResponse(request, response) {
		t.Fatal("request carrying a cookie must not be cached")
	}
	request.Header.Del("Cookie")
	for _, privatePath := range []string{"/api/v1/server/preferences", "/api/v1/alerts/manage-token", "/api/v1/admin/users", "/api/v1/captcha", "/api/autodiscover"} {
		request.URL.Path = privatePath
		if cacheablePublicResponse(request, response) {
			t.Errorf("private path %q was allowed into response cache", privatePath)
		}
	}
	if !strings.Contains(responseCacheKey(request), "\n") {
		t.Fatal("cache key must include its field separators")
	}
}

func TestResponseMaxAge(t *testing.T) {
	for _, test := range []struct {
		value string
		want  int64
		ok    bool
	}{
		{value: "public, max-age=60", want: 60, ok: true},
		{value: `public, max-age="15"`, want: 15, ok: true},
		{value: "public, max-age=0", want: 0, ok: true},
		{value: "public, max-age=9223372036854775807", ok: false},
		{value: "public", ok: false},
		{value: "public, max-age=invalid", ok: false},
	} {
		t.Run(test.value, func(t *testing.T) {
			got, ok := responseMaxAge(http.Header{"Cache-Control": []string{test.value}})
			if got != test.want || ok != test.ok {
				t.Errorf("responseMaxAge() = (%d, %t), want (%d, %t)", got, ok, test.want, test.ok)
			}
		})
	}
}
