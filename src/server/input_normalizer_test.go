package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestNormalizeRequestInputsTrimsQueryFormAndJSON(t *testing.T) {
	var queryValue, formValue string
	var jsonPayload map[string]any
	handler := (&Server{}).normalizeRequestInputs(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queryValue = r.URL.Query().Get("q")
		formValue = r.FormValue("value")
		if r.Body != nil && strings.Contains(r.Header.Get("Content-Type"), "application/json") {
			if err := json.NewDecoder(r.Body).Decode(&jsonPayload); err != nil {
				t.Errorf("decode normalized JSON: %v", err)
			}
		}
	}))

	queryRequest := httptest.NewRequest(http.MethodGet, "/?q=+search+", nil)
	handler.ServeHTTP(httptest.NewRecorder(), queryRequest)
	if queryValue != "search" {
		t.Errorf("query value = %q, want trimmed text", queryValue)
	}

	formRequest := httptest.NewRequest(http.MethodPost, "/submit", strings.NewReader(url.Values{"value": {"  form text  "}}.Encode()))
	formRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	handler.ServeHTTP(httptest.NewRecorder(), formRequest)
	if formValue != "form text" {
		t.Errorf("form value = %q, want trimmed text", formValue)
	}

	jsonRequest := httptest.NewRequest(http.MethodPost, "/submit", strings.NewReader(`{"query":"  json text  ","nested":{"name":" nested text "}}`))
	jsonRequest.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(httptest.NewRecorder(), jsonRequest)
	if jsonPayload["query"] != "json text" {
		t.Errorf("JSON query = %#v, want trimmed text", jsonPayload["query"])
	}
	nested, ok := jsonPayload["nested"].(map[string]any)
	if !ok || nested["name"] != "nested text" {
		t.Errorf("nested JSON value = %#v, want trimmed text", jsonPayload["nested"])
	}
}

func TestNormalizeRequestInputsRejectsMalformedQuery(t *testing.T) {
	called := false
	handler := (&Server{}).normalizeRequestInputs(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}))
	request := httptest.NewRequest(http.MethodGet, "/?q=valid", nil)
	request.URL.RawQuery = "q=%zz"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if called {
		t.Fatal("handler ran with malformed query encoding")
	}
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestNormalizeRequestInputsTrimsPastedTokenFormText(t *testing.T) {
	var token string
	handler := (&Server{}).normalizeRequestInputs(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token = r.FormValue("owner_token")
	}))
	request := httptest.NewRequest(http.MethodPost, "/server/preferences/token/restore", strings.NewReader("owner_token=%20secret%20"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	handler.ServeHTTP(httptest.NewRecorder(), request)
	if token != "secret" {
		t.Errorf("pasted token = %q, want trimmed text", token)
	}
}

func TestNormalizeRequestInputsPreservesMCPProtocolFieldsAndTrimsArguments(t *testing.T) {
	var payload map[string]any
	handler := (&Server{}).normalizeRequestInputs(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode normalized MCP JSON: %v", err)
		}
	}))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/server/mcp", strings.NewReader(`{"jsonrpc":" 2.0 ","id":"  request-7 ","method":" tools/call ","params":{"name":" search-tool ","arguments":{"query":"  search terms  "}}}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(httptest.NewRecorder(), request)
	if payload["jsonrpc"] != " 2.0 " || payload["id"] != "  request-7 " || payload["method"] != " tools/call " {
		t.Fatalf("MCP protocol framing was changed: %#v", payload)
	}
	params, ok := payload["params"].(map[string]any)
	if !ok {
		t.Fatalf("MCP params = %#v, want object", payload["params"])
	}
	if params["name"] != " search-tool " {
		t.Errorf("MCP tool identifier = %#v, want unchanged protocol identifier", params["name"])
	}
	arguments, ok := params["arguments"].(map[string]any)
	if !ok || arguments["query"] != "search terms" {
		t.Errorf("MCP tool arguments = %#v, want trimmed user text", params["arguments"])
	}
}

func TestNormalizeRequestInputsPreservesGraphQLOperationFields(t *testing.T) {
	var payload map[string]any
	handler := (&Server{}).normalizeRequestInputs(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode normalized GraphQL JSON: %v", err)
		}
	}))
	request := httptest.NewRequest(http.MethodPost, "/api/graphql", strings.NewReader(`{"query":"  { __typename }  ","operationName":" Operation ","variables":{"search":"  words  "},"extensions":{"persistedQuery":{"version":" 1 "}}}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(httptest.NewRecorder(), request)
	if payload["query"] != "{ __typename }" || payload["operationName"] != " Operation " {
		t.Fatalf("GraphQL operation fields = %#v, want trimmed query and unchanged operation name", payload)
	}
	variables, ok := payload["variables"].(map[string]any)
	if !ok || variables["search"] != "words" {
		t.Errorf("GraphQL variables = %#v, want trimmed user text", payload["variables"])
	}
	extensions, ok := payload["extensions"].(map[string]any)
	if !ok {
		t.Fatalf("GraphQL extensions = %#v, want object", payload["extensions"])
	}
	persisted, ok := extensions["persistedQuery"].(map[string]any)
	if !ok || persisted["version"] != " 1 " {
		t.Errorf("GraphQL extensions changed protocol data: %#v", extensions)
	}
}

func TestNormalizeFormValuesRejectsWhitespaceAroundSecretInput(t *testing.T) {
	path := "/test/password"
	previous, existed := formInputKinds[path]
	formInputKinds[path] = map[string]formInputKind{"password": formInputSecret}
	t.Cleanup(func() {
		if existed {
			formInputKinds[path] = previous
			return
		}
		delete(formInputKinds, path)
	})

	values := url.Values{"password": {" secret "}}
	if err := normalizeFormValues(path, values); err == nil {
		t.Fatal("normalizeFormValues accepted surrounding whitespace on a secret input")
	}
	if values.Get("password") != " secret " {
		t.Fatalf("secret input was changed to %q", values.Get("password"))
	}
}

func TestParseFormBooleanRejectsInvalidAndAcceptsCheckboxValue(t *testing.T) {
	parsed, err := parseFormBoolean(url.Values{"enabled": {"on"}}, "enabled")
	if err != nil || !parsed {
		t.Fatalf("parseFormBoolean(on) = %t, %v; want true, nil", parsed, err)
	}
	parsed, err = parseFormBoolean(url.Values{"enabled": {"not-a-boolean"}}, "enabled")
	if err == nil || parsed {
		t.Fatalf("parseFormBoolean(invalid) = %t, %v; want false and error", parsed, err)
	}
}
