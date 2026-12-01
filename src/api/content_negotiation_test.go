package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/apimgr/search/src/swagger"
)

func TestContentNegotiationMiddlewareFormatsTxtAlias(t *testing.T) {
	var routedPath string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		routedPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true,"data":"hello"}`))
	})
	middleware := (&Handler{}).ContentNegotiationMiddleware(next)

	request := httptest.NewRequest(http.MethodGet, APIPrefix+"/example.txt", nil)
	response := httptest.NewRecorder()
	middleware.ServeHTTP(response, request)

	if routedPath != APIPrefix+"/example" {
		t.Fatalf("routed path = %q, want .txt-stripped API path", routedPath)
	}
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if contentType := response.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/plain") {
		t.Fatalf("Content-Type = %q, want text/plain", contentType)
	}
	if response.Body.String() != "hello\n" {
		t.Fatalf("body = %q, want raw data with trailing newline", response.Body.String())
	}
}

func TestContentNegotiationMiddlewareConvertsStructuredDataToText(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"data":{"count":2,"name":"search"}}`))
	})
	middleware := (&Handler{}).ContentNegotiationMiddleware(next)

	request := httptest.NewRequest(http.MethodGet, APIPrefix+"/example", nil)
	request.Header.Set("Accept", "text/plain")
	response := httptest.NewRecorder()
	middleware.ServeHTTP(response, request)

	if contentType := response.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/plain") {
		t.Fatalf("Content-Type = %q, want text/plain", contentType)
	}
	if !strings.Contains(response.Body.String(), `"count": 2`) || !strings.Contains(response.Body.String(), `"name": "search"`) {
		t.Fatalf("structured response lost data fields: %s", response.Body.String())
	}
}

func TestContentNegotiationMiddlewareExplicitJSONBeatsHTTPTool(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"data":"hello"}`))
	})
	middleware := (&Handler{}).ContentNegotiationMiddleware(next)

	request := httptest.NewRequest(http.MethodGet, APIPrefix+"/example", nil)
	request.Header.Set("User-Agent", "curl/8.0")
	request.Header.Set("Accept", "application/json")
	response := httptest.NewRecorder()
	middleware.ServeHTTP(response, request)

	if contentType := response.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", contentType)
	}
	if response.Body.String() != `{"ok":true,"data":"hello"}` {
		t.Fatalf("JSON response changed: %s", response.Body.String())
	}
}

func TestContentNegotiationPreservesHandlerTextMedia(t *testing.T) {
	registry := swagger.NewRouteRegistry()
	if err := registry.Add(swagger.Route{
		Method: http.MethodGet, Path: APIPrefix + "/internal/text", OperationID: "internalText",
		Summary: "Internal text", Auth: "none", Response: "response text",
	}); err != nil {
		t.Fatalf("register route: %v", err)
	}
	handler := &Handler{routeRegistry: registry}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("plain protocol response\n"))
	})
	request := httptest.NewRequest(http.MethodGet, APIPrefix+"/internal/text", nil)
	request.Header.Set("User-Agent", "curl/8.0")
	response := httptest.NewRecorder()
	handler.ContentNegotiationMiddleware(next).ServeHTTP(response, request)
	if got := response.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want handler-provided text media", got)
	}
	if got, want := response.Body.String(), "plain protocol response\n"; got != want {
		t.Fatalf("body = %q, want unchanged handler response %q", got, want)
	}
}

func TestJSONProtocolRoutesKeepJSONForHTTPTools(t *testing.T) {
	routes := []string{
		APIPrefix + "/server/swagger", "/api/swagger",
		APIPrefix + "/server/graphql", "/api/graphql",
		APIPrefix + "/server/mcp", "/api/mcp",
	}
	for _, path := range routes {
		t.Run(path, func(t *testing.T) {
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				_, _ = w.Write([]byte("{\"data\":{\"ok\":true}}\n"))
			})
			request := httptest.NewRequest(http.MethodGet, path, nil)
			request.Header.Set("User-Agent", "curl/8.0")
			response := httptest.NewRecorder()
			(&Handler{}).ContentNegotiationMiddleware(next).ServeHTTP(response, request)
			if contentType := response.Header().Get("Content-Type"); contentType != "application/json; charset=utf-8" {
				t.Errorf("Content-Type = %q, want JSON protocol content type", contentType)
			}
			if got, want := response.Body.String(), "{\"data\":{\"ok\":true}}\n"; got != want {
				t.Errorf("body = %q, want unchanged JSON body %q", got, want)
			}
		})
	}
}

func TestAPIRouteTextSerializerUsesDeclaredPrimaryAndMessage(t *testing.T) {
	route := swagger.Route{Method: http.MethodGet, Path: APIPrefix + "/example", Message: "Retrieved successfully"}
	body := []byte(`{"ok":true,"data":{"id":"item-7","stats":{"requests_24h":12},"labels":["one","two"]}}`)
	formatted, err := apiResponseTextForRoute(body, route)
	if err != nil {
		t.Fatalf("serialize route response: %v", err)
	}
	want := "OK: Retrieved successfully\nid: item-7\nstats.requests_24h: 12\nlabels: one, two\n"
	if got := string(formatted); got != want {
		t.Fatalf("text response = %q, want %q", got, want)
	}

	route.Primary = "id"
	formatted, err = apiResponseTextForRoute(body, route)
	if err != nil {
		t.Fatalf("serialize primary route response: %v", err)
	}
	if got := string(formatted); got != "item-7\n" {
		t.Fatalf("primary text response = %q, want item-7 newline", got)
	}
}

func TestAPIRouteTextSerializerPreservesResponseFieldOrder(t *testing.T) {
	route := swagger.Route{
		Method: http.MethodGet, Path: APIPrefix + "/ordered",
		Message: "Retrieved successfully",
		Response: struct {
			Data struct {
				Zeta  string `json:"zeta"`
				Alpha string `json:"alpha"`
			} `json:"data"`
		}{},
	}
	body := []byte(`{"ok":true,"data":{"zeta":"first","alpha":"second"}}`)
	formatted, err := apiResponseTextForRoute(body, route)
	if err != nil {
		t.Fatalf("serialize ordered route response: %v", err)
	}
	if got, want := string(formatted), "OK: Retrieved successfully\nzeta: first\nalpha: second\n"; got != want {
		t.Fatalf("text response = %q, want declared response order %q", got, want)
	}
}

func TestRouteTextMessagesUseOperationDefaults(t *testing.T) {
	tests := []struct {
		method string
		want   string
	}{
		{"GET", "Retrieved successfully"},
		{"POST", "Created successfully"},
		{"POST", "OK"},
		{"PUT", "Updated successfully"},
		{"PATCH", "Updated successfully"},
		{"DELETE", "Deleted successfully"},
	}
	for _, test := range tests {
		t.Run(test.method+"/"+test.want, func(t *testing.T) {
			var response any
			if test.want == "Created successfully" {
				response = struct {
					Data struct {
						ID string `json:"id"`
					} `json:"data"`
				}{}
			}
			route := swagger.Route{Method: test.method, Response: response, Message: test.want}
			if got := routeMessage(route); got != test.want {
				t.Errorf("routeMessage() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestAPIRouteTextSerializerPreservesErrorStatusText(t *testing.T) {
	route := swagger.Route{Method: http.MethodGet, Path: APIPrefix + "/items", Message: "Retrieved successfully"}
	body := []byte(`{"ok":false,"error":"NOT_FOUND","message":"Resource not found"}`)
	formatted, err := apiResponseTextForRoute(body, route)
	if err != nil {
		t.Fatalf("serialize error response: %v", err)
	}
	if got := string(formatted); got != "ERROR: NOT_FOUND: Resource not found\n" {
		t.Fatalf("error text = %q", got)
	}
}

func TestContentNegotiationPreservesErrorStatusHeadersAndFinalNewline(t *testing.T) {
	handler := &Handler{}
	route := swagger.Route{
		Method: http.MethodGet, Path: APIPrefix + "/missing", OperationID: "getMissing",
		Summary: "Read missing resource", Auth: "none", Response: APIResponse{},
	}
	handler.routeRegistry = swagger.NewRouteRegistry()
	if err := handler.routeRegistry.Add(route); err != nil {
		t.Fatalf("add route metadata: %v", err)
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"ok":false,"error":"NOT_FOUND","message":"Resource not found"}`))
	})
	request := httptest.NewRequest(http.MethodGet, route.Path, nil)
	request.Header.Set("Accept", "text/plain")
	response := httptest.NewRecorder()
	handler.ContentNegotiationMiddleware(next).ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
	if got, want := response.Header().Get("Content-Type"), "text/plain; charset=utf-8"; got != want {
		t.Errorf("Content-Type = %q, want %q", got, want)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if !strings.Contains(response.Header().Get("Vary"), "Accept") {
		t.Errorf("Vary = %q, want Accept", response.Header().Get("Vary"))
	}
	if got, want := response.Body.String(), "ERROR: NOT_FOUND: Resource not found\n"; got != want {
		t.Errorf("text error = %q, want %q", got, want)
	}
}

func TestBinaryAPIRoutesBypassTextAndRejectTxtAliases(t *testing.T) {
	registry := swagger.NewRouteRegistry()
	if err := registry.Add(swagger.Route{
		Method: http.MethodGet, Path: APIPrefix + "/binary-fixture", OperationID: "getBinaryFixture",
		Summary: "Binary fixture", Auth: "none", Binary: "application/octet-stream",
	}); err != nil {
		t.Fatalf("register binary fixture: %v", err)
	}
	handler := &Handler{routeRegistry: registry}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("binary-image"))
	})
	middleware := handler.ContentNegotiationMiddleware(next)
	request := httptest.NewRequest(http.MethodGet, APIPrefix+"/binary-fixture", nil)
	request.Header.Set("Accept", "text/plain")
	response := httptest.NewRecorder()
	middleware.ServeHTTP(response, request)
	if got := response.Body.String(); got != "binary-image" || response.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("binary response changed: content-type=%q body=%q", response.Header().Get("Content-Type"), got)
	}

	request = httptest.NewRequest(http.MethodGet, APIPrefix+"/binary-fixture.txt", nil)
	request.Header.Set("Accept", "text/plain")
	response = httptest.NewRecorder()
	middleware.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("binary .txt status = %d, want 404", response.Code)
	}
	if contentType := response.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/plain") {
		t.Fatalf("binary .txt content type = %q, want text/plain", contentType)
	}
	if !strings.HasPrefix(response.Body.String(), "ERROR: NOT_FOUND: ") {
		t.Fatalf("binary .txt error body = %q", response.Body.String())
	}
}

func TestHealthRouteTextNegotiationUsesCanonicalFlatFormatter(t *testing.T) {
	health := HealthResponse{
		Project:   ProjectInfo{Name: "Search", Tagline: "Fast", Description: "Private search"},
		Status:    "healthy",
		Version:   "1.2.3",
		GoVersion: "go1.test",
		Build:     BuildInfo{Commit: "abc1234", Date: "2026-11-01T00:00:00Z"},
		Uptime:    "2d 1h",
		Mode:      "production",
		Timestamp: "2026-11-29T12:00:00Z",
	}
	body, err := json.Marshal(health)
	if err != nil {
		t.Fatalf("marshal health fixture: %v", err)
	}
	want := formatHealthText(health)
	for _, path := range []string{APIPrefix + "/server/healthz", APIPrefix + "/server/healthz.txt", "/api/healthz"} {
		t.Run(path, func(t *testing.T) {
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				_, _ = w.Write(body)
			})
			request := httptest.NewRequest(http.MethodGet, path, nil)
			request.Header.Set("User-Agent", "curl/8.0")
			response := httptest.NewRecorder()
			(&Handler{}).ContentNegotiationMiddleware(next).ServeHTTP(response, request)
			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", response.Code)
			}
			if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/plain") {
				t.Fatalf("Content-Type = %q, want text/plain", got)
			}
			if got := response.Body.String(); got != want {
				t.Fatalf("health text = %q, want %q", got, want)
			}
		})
	}
}
