package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/apimgr/search/src/config"
	"github.com/apimgr/search/src/mode"
	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
)

func TestRegisteredRoutesAreMountedFromRouteValues(t *testing.T) {
	handler := &Handler{}
	router := chi.NewRouter()
	handler.RegisterRoutes(router)
	routes := handler.RegisteredRoutes()
	if len(routes) == 0 {
		t.Fatal("API route registry is empty")
	}
	seen := make(map[string]struct{}, len(routes))
	for _, route := range routes {
		key := route.Method + " " + route.Path
		if _, exists := seen[key]; exists {
			t.Errorf("duplicate route %s", key)
		}
		seen[key] = struct{}{}
		if route.Handler == nil {
			t.Errorf("route %s has no mounted handler", key)
		}
		if route.OperationID == "" || route.Summary == "" {
			t.Errorf("route %s is missing shared OpenAPI metadata", key)
		}
		if route.OperationID == "" {
			t.Errorf("route %s is missing an operation ID", key)
		}
		if route.Auth == "" {
			t.Errorf("route %s is missing auth metadata", key)
		}
	}
	mounted := make(map[string]struct{})
	for _, route := range router.Routes() {
		for method := range route.Handlers {
			if method == http.MethodHead {
				continue
			}
			mounted[method+" "+route.Pattern] = struct{}{}
		}
	}
	if len(mounted) != len(seen) {
		t.Errorf("mounted route count = %d, route registry count = %d", len(mounted), len(seen))
	}
	for key := range mounted {
		if _, exists := seen[key]; !exists {
			t.Errorf("mounted route %s has no canonical Route value", key)
		}
	}
}

func TestAPIErrorDebugContextIsDebugOnly(t *testing.T) {
	for _, testCase := range []struct {
		name        string
		debug       bool
		status      int
		wantContext bool
	}{
		{name: "production error strips debug fields", status: http.StatusBadRequest},
		{name: "debug error includes safe context", debug: true, status: http.StatusBadRequest, wantContext: true},
		{name: "debug success has no debug context", debug: true, status: http.StatusOK},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			previousMode := mode.GetCurrentAppMode()
			previousDebug := mode.IsDebugEnabled()
			if testCase.debug {
				mode.SetAppMode("debug")
			} else {
				mode.SetAppMode("production")
			}
			defer func() {
				mode.SetAppMode(previousMode.String())
				mode.SetDebugEnabled(previousDebug)
			}()
			handler := &Handler{config: config.DefaultServerConfig()}
			response := httptest.NewRecorder()
			payload := &routeAPIResponse[map[string]string]{OK: false, Error: "VALIDATION_FAILED", Message: "invalid input", Debug: map[string]any{"secret": "must be stripped"}}
			handler.jsonResponse(response, testCase.status, payload)

			var decoded map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			debugContext, exists := decoded["_debug"].(map[string]any)
			if exists != testCase.wantContext {
				t.Fatalf("_debug present = %t, want %t; response=%s", exists, testCase.wantContext, response.Body.String())
			}
			if exists && (debugContext["error_code"] != "VALIDATION_FAILED" || debugContext["http_status"] != float64(testCase.status)) {
				t.Fatalf("_debug = %#v, want safe code/status context", debugContext)
			}
		})
	}
}

func TestValidationDebugContextUsesFieldRuleAndRedactsSecrets(t *testing.T) {
	type requestModel struct {
		Display string `json:"display" validate:"min=3"`
		Passkey string `json:"passkey" validate:"min=20" secret:"true"`
	}
	request := requestModel{Display: "x", Passkey: "sensitive-value"}
	validationError := validator.New().Struct(request)
	debug := validationDebugContext(request, validationError)
	if debug["check"] != "validation" || debug["field"] != "display" || debug["rule"] != "min" || debug["input"] != "x" {
		t.Fatalf("ordinary validation context = %#v", debug)
	}
	secretError := validator.New().Struct(struct {
		Passkey string `json:"passkey" validate:"min=20" secret:"true"`
	}{Passkey: "sensitive-value"})
	secretDebug := validationDebugContext(struct {
		Passkey string `json:"passkey" validate:"min=20" secret:"true"`
	}{Passkey: "sensitive-value"}, secretError)
	if secretDebug["input"] != "[redacted]" {
		t.Fatalf("secret input was not redacted: %#v", secretDebug)
	}
}

func TestStrictOwnerRateLimitDebugContext(t *testing.T) {
	previousMode := mode.GetCurrentAppMode()
	previousDebug := mode.IsDebugEnabled()
	defer func() {
		mode.SetAppMode(previousMode.String())
		mode.SetDebugEnabled(previousDebug)
	}()
	mode.SetAppMode("debug")
	handler := &Handler{strictRateLimit: func(*http.Request) (bool, time.Duration, map[string]any) {
		return false, 12 * time.Second, map[string]any{
			"check": "rate_limit", "rate_limit_class": "strict", "rate_limit_count": 11,
			"rate_limit_window_seconds": 900, "rate_limit_threshold": 10, "rate_limit_reset_seconds": 12,
		}
	}}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/server/preferences/token/rotate", nil)
	handler.strictOwnerAction(func(http.ResponseWriter, *http.Request) {
		t.Fatal("rate-limited request reached handler")
	}).ServeHTTP(response, request)
	var decoded map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	debug, ok := decoded["_debug"].(map[string]any)
	if !ok || debug["rate_limit_count"] != float64(11) || debug["rate_limit_threshold"] != float64(10) || debug["rate_limit_reset_seconds"] != float64(12) {
		t.Fatalf("rate-limit debug context = %#v", decoded["_debug"])
	}
}
