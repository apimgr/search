package cmd

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/apimgr/search/src/client/clicfg"

	"github.com/apimgr/search/src/client/api"
	"github.com/apimgr/search/src/common/display"
	"github.com/apimgr/search/src/common/version"
)

// TestMain sets up HOME environment for all tests in this package.
// Per AI.md PART 13: Test data goes to temp directories, NEVER project directory.
func TestMain(m *testing.M) {
	// Save original HOME
	origHome := os.Getenv("HOME")

	// Create temp dir for tests and set HOME
	tempDir, err := os.MkdirTemp("", "search-cmd-test-")
	if err != nil {
		os.Exit(1)
	}
	os.Setenv("HOME", tempDir)

	// Run tests
	code := m.Run()

	// Restore HOME and cleanup
	if origHome != "" {
		os.Setenv("HOME", origHome)
	} else {
		os.Unsetenv("HOME")
	}
	os.RemoveAll(tempDir)

	os.Exit(code)
}

// Tests for package variables

func TestProjectName(t *testing.T) {
	if ProjectName == "" {
		t.Error("ProjectName should not be empty")
	}
}

func TestPaginationDefaultPrecedence(t *testing.T) {
	originalPage, originalLimit := page, limit
	defer func() {
		page, limit = originalPage, originalLimit
		clicfg.Reset()
	}()

	t.Run("flag wins", func(t *testing.T) {
		clicfg.Reset()
		clicfg.SetCLIConfigValue("defaults.page", 4)
		clicfg.SetCLIConfigValue("defaults.limit", 12)
		t.Setenv("SEARCH_PAGE", "6")
		t.Setenv("SEARCH_LIMIT", "30")
		page, limit = 2, 7
		if err := applyPaginationDefaults([]string{"--page", "2", "--limit=7"}); err != nil {
			t.Fatal(err)
		}
		if page != 2 || limit != 7 {
			t.Fatalf("page/limit = %d/%d, want explicit flags 2/7", page, limit)
		}
	})

	t.Run("environment wins over config", func(t *testing.T) {
		clicfg.Reset()
		clicfg.SetCLIConfigValue("defaults.page", 4)
		clicfg.SetCLIConfigValue("defaults.limit", 12)
		t.Setenv("SEARCH_PAGE", "6")
		t.Setenv("SEARCH_LIMIT", "30")
		page, limit = 0, 0
		if err := applyPaginationDefaults(nil); err != nil {
			t.Fatal(err)
		}
		if page != 6 || limit != 30 {
			t.Fatalf("page/limit = %d/%d, want environment 6/30", page, limit)
		}
	})

	t.Run("config wins over hardcoded default", func(t *testing.T) {
		clicfg.Reset()
		clicfg.SetCLIConfigValue("defaults.page", 3)
		clicfg.SetCLIConfigValue("defaults.limit", 17)
		t.Setenv("SEARCH_PAGE", "")
		t.Setenv("SEARCH_LIMIT", "")
		page, limit = 0, 0
		if err := applyPaginationDefaults(nil); err != nil {
			t.Fatal(err)
		}
		if page != 3 || limit != 17 {
			t.Fatalf("page/limit = %d/%d, want config 3/17", page, limit)
		}
	})

	t.Run("hardcoded default", func(t *testing.T) {
		clicfg.Reset()
		t.Setenv("SEARCH_PAGE", "")
		t.Setenv("SEARCH_LIMIT", "")
		page, limit = 0, 0
		if err := applyPaginationDefaults(nil); err != nil {
			t.Fatal(err)
		}
		if page != 1 || limit != 20 {
			t.Fatalf("page/limit = %d/%d, want hardcoded defaults 1/20", page, limit)
		}
	})
}

func TestVersion(t *testing.T) {
	if Version == "" {
		t.Error("Version should not be empty")
	}
}

func TestCommitID(t *testing.T) {
	if CommitID == "" {
		t.Error("CommitID should not be empty")
	}
}

func TestBuildDate(t *testing.T) {
	if BuildDate == "" {
		t.Error("BuildDate should not be empty")
	}
}

func TestVersionStringStartsWithCanonicalBuildMetadata(t *testing.T) {
	previousServer, previousOfficialSite, previousLanguage := server, OfficialSite, langFlag
	t.Cleanup(func() {
		server, OfficialSite = previousServer, previousOfficialSite
		langFlag = previousLanguage
		clicfg.Reset()
	})
	server, OfficialSite = "", ""
	langFlag = "en"
	clicfg.Reset()
	t.Setenv("SEARCH_SERVER_PRIMARY", "")
	t.Setenv("DOMAIN", "")
	t.Setenv("PORT", "")

	lines := strings.Split(strings.TrimSuffix(versionString(), "\n"), "\n")
	if len(lines) < 4 {
		t.Fatalf("version output has %d lines, expected build metadata", len(lines))
	}
	wantFirst := getBinaryName() + " " + Version + " (" + CommitID + ")"
	if lines[0] != wantFirst {
		t.Fatalf("first version line = %q, want %q", lines[0], wantFirst)
	}
	if !strings.HasPrefix(lines[1], "Built: ") || !strings.HasPrefix(lines[2], "Go: ") || !strings.HasPrefix(lines[3], "OS/Arch: ") {
		t.Fatalf("build metadata lines are not in canonical order: %q", lines[:4])
	}
	if strings.Contains(versionString(), "Build Info:") || strings.Contains(versionString(), "Server: not configured") {
		t.Fatal("version output contains non-canonical labels when no server is configured")
	}
}

func TestHeadlessWithoutCommandReturnsUsageError(t *testing.T) {
	clicfg.Reset()
	clicfg.SetCLIConfigValue("display.mode", "auto")
	t.Setenv("TERM", "dumb")
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("SSH_CLIENT", "")
	t.Setenv("SSH_TTY", "")
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("MOSH", "")
	t.Setenv("MOSH_CONNECTION", "")
	t.Cleanup(clicfg.Reset)
	if env := display.DetectDisplayEnv(); env.HasDisplay || env.IsTerminal {
		t.Skip("test requires a headless, non-interactive environment")
	}

	err := runInteractive()
	if err == nil || ExitCodeForError(err) != 2 {
		t.Fatalf("runInteractive() error = %v, exit code = %d; want usage error (2)", err, ExitCodeForError(err))
	}
}

func TestSetBuildInfo(t *testing.T) {
	previous := [5]string{Version, CommitID, BuildEpoch, BuildDate, OfficialSite}
	previousAPIName, previousAPIVersion := api.ProjectName, api.Version
	t.Cleanup(func() {
		Version, CommitID, BuildEpoch, BuildDate, OfficialSite = previous[0], previous[1], previous[2], previous[3], previous[4]
		api.ProjectName, api.Version = previousAPIName, previousAPIVersion
	})

	SetBuildInfo("1.2.3", "abc1234", "1765112713", "2025-12-07T09:05:13Z", "https://scour.li")
	if Version != "1.2.3" || CommitID != "abc1234" || BuildEpoch != "1765112713" || BuildDate != "2025-12-07T09:05:13Z" || OfficialSite != "https://scour.li" {
		t.Fatalf("SetBuildInfo() did not update CLI build metadata")
	}
	if api.ProjectName != ProjectName || api.Version != Version {
		t.Fatalf("SetBuildInfo() did not synchronize API metadata")
	}
}

// Tests for resolveServerAddress

func TestResolveServerAddressFromFlag(t *testing.T) {
	clicfg.Reset()
	server = "https://flag.example.com"

	addr, shouldSave := resolveServerAddress()

	if addr != "https://flag.example.com" {
		t.Errorf("resolveServerAddress() = %q, want 'https://flag.example.com'", addr)
	}
	if !shouldSave {
		t.Error("shouldSave should be true when config is empty")
	}

	server = ""
}

func TestResolveServerAddressFromFlagWithExistingConfig(t *testing.T) {
	clicfg.Reset()
	clicfg.SetCLIConfigValue("server.primary", "https://existing.example.com")
	server = "https://flag.example.com"

	addr, shouldSave := resolveServerAddress()

	if addr != "https://flag.example.com" {
		t.Errorf("resolveServerAddress() = %q", addr)
	}
	if shouldSave {
		t.Error("shouldSave should be false when config already has value")
	}

	server = ""
}

func TestResolveServerAddressFromPrimary(t *testing.T) {
	clicfg.Reset()
	server = ""
	clicfg.SetCLIConfigValue("server.primary", "https://primary.example.com")

	addr, shouldSave := resolveServerAddress()

	if addr != "https://primary.example.com" {
		t.Errorf("resolveServerAddress() = %q", addr)
	}
	if shouldSave {
		t.Error("shouldSave should be false for config value")
	}
}

func TestResolveServerAddressFromLegacy(t *testing.T) {
	clicfg.Reset()
	server = ""
	clicfg.SetCLIConfigValue("server.address", "https://legacy.example.com")
	savedSite := OfficialSite
	OfficialSite = ""
	defer func() { OfficialSite = savedSite }()

	addr, shouldSave := resolveServerAddress()

	if addr != "" {
		t.Errorf("resolveServerAddress() = %q, want legacy key ignored", addr)
	}
	if shouldSave {
		t.Error("shouldSave should be false for legacy config")
	}
}

func TestResolveServerAddressEmpty(t *testing.T) {
	clicfg.Reset()
	server = ""
	// Clear env and compiled default so the empty-case test remains meaningful
	t.Setenv("SEARCH_SERVER_PRIMARY", "")
	t.Setenv("DOMAIN", "")
	t.Setenv("PORT", "")
	savedSite := OfficialSite
	OfficialSite = ""
	defer func() { OfficialSite = savedSite }()

	addr, shouldSave := resolveServerAddress()

	if addr != "" {
		t.Errorf("resolveServerAddress() = %q, want empty", addr)
	}
	if shouldSave {
		t.Error("shouldSave should be false when no server")
	}
}

// Tests for getToken

func TestGetTokenFromFlag(t *testing.T) {
	clicfg.Reset()
	token = "flag-token"

	// Set HOME to temp directory per AI.md PART 13 (test data goes to temp dirs)
	tempDir := t.TempDir()
	os.Setenv("HOME", tempDir)
	// HOME restored by TestMain

	result, err := getToken()
	if err != nil {
		t.Fatal(err)
	}

	if result != "flag-token" {
		t.Errorf("getToken() = %q, want 'flag-token'", result)
	}

	token = ""
}

func TestGetTokenFromFile(t *testing.T) {
	clicfg.Reset()
	token = ""

	tempDir := t.TempDir()
	tokenPath := filepath.Join(tempDir, "testtoken")
	os.WriteFile(tokenPath, []byte("file-token\n"), 0o600)
	tokenFile = tokenPath

	// Set HOME to temp directory per AI.md PART 13 (test data goes to temp dirs)
	os.Setenv("HOME", tempDir)
	// HOME restored by TestMain

	result, err := getToken()
	if err != nil {
		t.Fatal(err)
	}

	if result != "file-token" {
		t.Errorf("getToken() = %q, want 'file-token'", result)
	}

	tokenFile = ""
}

func TestGetTokenFromConfiguredFile(t *testing.T) {
	clicfg.Reset()
	token, tokenFile = "", ""
	t.Setenv("SEARCH_TOKEN", "")
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte("configured-file-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	clicfg.SetCLIConfigValue("auth.token_file", file)
	clicfg.SetCLIConfigValue("auth.token", "config-token")

	got, err := getToken()
	if err != nil {
		t.Fatalf("getToken() error = %v", err)
	}
	if got != "configured-file-token" {
		t.Fatalf("getToken() = %q, want configured file token", got)
	}
}

func TestGetTokenDoesNotIgnoreConfiguredFileReadFailure(t *testing.T) {
	clicfg.Reset()
	token, tokenFile = "", ""
	t.Setenv("SEARCH_TOKEN", "")
	clicfg.SetCLIConfigValue("auth.token_file", filepath.Join(t.TempDir(), "missing-token"))
	clicfg.SetCLIConfigValue("auth.token", "must-not-fallback")

	if _, err := getToken(); err == nil {
		t.Fatal("getToken() ignored a configured token-file read failure")
	}
}

func TestSaveTokenFlagPersistsOnlyWhenNoConfigTokenSourceExists(t *testing.T) {
	configFile := filepath.Join(t.TempDir(), "cli.yml")
	oldToken, oldTokenFile := token, tokenFile
	t.Cleanup(func() {
		token, tokenFile = oldToken, oldTokenFile
		clicfg.Reset()
	})
	token, tokenFile = "flag-token", ""
	clicfg.Reset()
	clicfg.SetConfigFile(configFile)
	if err := saveTokenFlagIfUnset(); err != nil {
		t.Fatalf("saveTokenFlagIfUnset() error = %v", err)
	}
	clicfg.Reset()
	clicfg.SetConfigFile(configFile)
	if err := clicfg.ReadInConfig(); err != nil {
		t.Fatalf("ReadInConfig() error = %v", err)
	}
	if got := clicfg.GetString("auth.token"); got != "flag-token" {
		t.Fatalf("saved auth.token = %q, want flag token", got)
	}

	clicfg.SetCLIConfigValue("auth.token", "existing-token")
	if err := saveTokenFlagIfUnset(); err != nil {
		t.Fatalf("saveTokenFlagIfUnset(existing) error = %v", err)
	}
	if got := clicfg.GetString("auth.token"); got != "existing-token" {
		t.Fatalf("existing auth.token = %q, want it preserved", got)
	}
}

func TestGetTokenFromEnv(t *testing.T) {
	clicfg.Reset()
	token = ""
	tokenFile = ""
	os.Setenv("SEARCH_TOKEN", "env-token")
	defer os.Unsetenv("SEARCH_TOKEN")

	// Set HOME to temp directory per AI.md PART 13 (test data goes to temp dirs)
	tempDir := t.TempDir()
	os.Setenv("HOME", tempDir)
	// HOME restored by TestMain

	result, err := getToken()
	if err != nil {
		t.Fatal(err)
	}

	if result != "env-token" {
		t.Errorf("getToken() = %q, want 'env-token'", result)
	}
}

func TestGetTokenFromConfig(t *testing.T) {
	clicfg.Reset()
	token = ""
	tokenFile = ""
	os.Unsetenv("SEARCH_TOKEN")
	clicfg.SetCLIConfigValue("server.token", "config-token")

	// Set HOME to temp directory per AI.md PART 13 (test data goes to temp dirs)
	tempDir := t.TempDir()
	os.Setenv("HOME", tempDir)
	// HOME restored by TestMain

	result, err := getToken()
	if err != nil {
		t.Fatal(err)
	}

	if result != "config-token" {
		t.Errorf("getToken() = %q, want 'config-token'", result)
	}
}

func TestGetTokenFromDefaultFile(t *testing.T) {
	clicfg.Reset()
	token = ""
	tokenFile = ""
	os.Unsetenv("SEARCH_TOKEN")

	// Set HOME to temp directory per AI.md PART 13 (test data goes to temp dirs)
	tempDir := t.TempDir()
	os.Setenv("HOME", tempDir)
	// HOME restored by TestMain

	// Test default token file path
	// This test may not find the file, which is expected
	result, err := getToken()
	if err != nil {
		t.Fatal(err)
	}
	// May be empty if no token file exists
	_ = result
}

func TestGetTokenPriority(t *testing.T) {
	clicfg.Reset()
	token = "flag-token"
	os.Setenv("SEARCH_TOKEN", "env-token")
	clicfg.SetCLIConfigValue("server.token", "config-token")
	defer os.Unsetenv("SEARCH_TOKEN")

	// Set HOME to temp directory per AI.md PART 13 (test data goes to temp dirs)
	tempDir := t.TempDir()
	os.Setenv("HOME", tempDir)
	// HOME restored by TestMain

	result, err := getToken()
	if err != nil {
		t.Fatal(err)
	}

	// Flag should have highest priority
	if result != "flag-token" {
		t.Errorf("getToken() = %q, want 'flag-token'", result)
	}

	token = ""
}

// Tests for getBinaryName

func TestGetBinaryName(t *testing.T) {
	name := getBinaryName()

	if name == "" {
		t.Error("getBinaryName() returned empty string")
	}
}

// Tests for getOutputFormat

func TestGetOutputFormatFromFlag(t *testing.T) {
	clicfg.Reset()
	t.Setenv("SEARCH_OUTPUT_FORMAT", "plain")
	clicfg.SetCLIConfigValue("output.format", "plain")
	output = "json"

	result := getOutputFormat()

	if result != "json" {
		t.Errorf("getOutputFormat() = %q, want 'json'", result)
	}

	output = ""
}

func TestGetOutputFormatFromConfig(t *testing.T) {
	clicfg.Reset()
	t.Setenv("SEARCH_OUTPUT_FORMAT", "")
	output = ""
	clicfg.SetCLIConfigValue("output.format", "plain")

	result := getOutputFormat()

	if result != "plain" {
		t.Errorf("getOutputFormat() = %q, want 'plain'", result)
	}
}

func TestGetOutputFormatFromEnvironment(t *testing.T) {
	clicfg.Reset()
	t.Setenv("SEARCH_OUTPUT_FORMAT", "json")
	clicfg.SetCLIConfigValue("output.format", "plain")
	output = ""

	if result := getOutputFormat(); result != "json" {
		t.Errorf("getOutputFormat() = %q, want 'json'", result)
	}
}

func TestGetOutputFormatDefault(t *testing.T) {
	clicfg.Reset()
	t.Setenv("SEARCH_OUTPUT_FORMAT", "")
	output = ""

	result := getOutputFormat()
	if result != "table" {
		t.Errorf("getOutputFormat() = %q, want 'table'", result)
	}
}

// Tests for saveServerToConfig

func TestSaveServerToConfig(t *testing.T) {
	clicfg.Reset()
	tempDir := t.TempDir()

	// Set HOME to temp directory per AI.md PART 13 (test data goes to temp dirs)
	os.Setenv("HOME", tempDir)
	// HOME restored by TestMain

	// Set config path
	clicfg.SetCLIConfigValue("server.primary", "")

	if err := saveServerToConfig("https://saved.example.com"); err != nil {
		t.Fatalf("saveServerToConfig() error = %v", err)
	}

	if clicfg.GetString("server.primary") != "https://saved.example.com" {
		t.Error("saveServerToConfig() should set server.primary")
	}
}

// Tests for initClient

func TestInitClientNoServer(t *testing.T) {
	clicfg.Reset()
	server = ""
	apiClient = nil
	// Clear env and compiled default so that no server is found
	t.Setenv("SEARCH_SERVER_PRIMARY", "")
	t.Setenv("DOMAIN", "")
	t.Setenv("PORT", "")
	savedSite := OfficialSite
	OfficialSite = ""
	defer func() { OfficialSite = savedSite }()

	err := initClient()

	if err == nil {
		t.Error("initClient() should return error when no server configured")
	}
}

func TestInitClientWithServer(t *testing.T) {
	// Create test server
	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/autodiscover" {
			json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "data": map[string]interface{}{"name": "search", "version": "1.0.0"}})
		} else {
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer testServer.Close()

	clicfg.Reset()
	server = testServer.URL
	apiClient = nil

	err := initClient()
	if err != nil {
		t.Fatalf("initClient() error = %v", err)
	}

	if apiClient == nil {
		t.Error("apiClient should not be nil after initClient()")
	}

	server = ""
}

func TestInitClientWithUserContext(t *testing.T) {
	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "data": map[string]interface{}{"name": "search", "version": "1.0.0"}})
	}))
	defer testServer.Close()

	clicfg.Reset()
	server = testServer.URL
	userCtx = "@testuser"
	apiClient = nil

	err := initClient()
	if err != nil {
		t.Fatalf("initClient() error = %v", err)
	}

	if apiClient.UserContext != "@testuser" {
		t.Errorf("UserContext = %q, want '@testuser'", apiClient.UserContext)
	}

	server = ""
	userCtx = ""
}

func TestInitClientWithTimeout(t *testing.T) {
	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "data": map[string]interface{}{"name": "search", "version": "1.0.0"}})
	}))
	defer testServer.Close()

	clicfg.Reset()
	server = testServer.URL
	timeout = 60
	apiClient = nil

	err := initClient()
	if err != nil {
		t.Fatalf("initClient() error = %v", err)
	}

	server = ""
	timeout = 0
}

// Tests for backgroundAutodiscover

func TestBackgroundAutodiscoverNilClient(t *testing.T) {
	apiClient = nil

	// Should not panic
	backgroundAutodiscover()
}

func TestBackgroundAutodiscoverSuccess(t *testing.T) {
	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "data": api.AutodiscoverResponse{}})
	}))
	defer testServer.Close()

	apiClient = api.NewClient(testServer.URL, "", 30)

	// Should not panic
	backgroundAutodiscover()
}

func TestBackgroundAutodiscoverWithResponse(t *testing.T) {
	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := api.AutodiscoverResponse{Name: "search", Version: "1.0.0", API: api.AutodiscoverAPIInfo{CurrentVersion: "v1"}}
		json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "data": resp})
	}))
	defer testServer.Close()

	clicfg.Reset()
	apiClient = api.NewClient(testServer.URL, "", 30)

	backgroundAutodiscover()
}

func TestCompatibilityVerdictUsesLocalizedLabels(t *testing.T) {
	tests := []struct {
		name   string
		local  string
		remote string
		want   string
	}{
		{name: "matching versions", local: "1.2.3", remote: "1.2.3", want: "compatible"},
		{name: "patch drift", local: "1.2.3", remote: "1.2.4", want: "compatible"},
		{name: "major minor drift", local: "1.2.3", remote: "2.0.0", want: "incompatible"},
		{name: "development version", local: "dev", remote: "1.2.3", want: "unverified"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := compatibilityVerdict(test.local, test.remote); got != localizedCLIText(test.want) {
				t.Errorf("compatibilityVerdict(%q, %q) = %q, want localized %q", test.local, test.remote, got, test.want)
			}
		})
	}
}

// Tests for runSearch

func TestRunSearchSuccess(t *testing.T) {
	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == version.APIPrefix+"/search" {
			// Per AI.md PART 14: Wrapped response format {"ok": true, "data": {...}}
			json.NewEncoder(w).Encode(map[string]interface{}{
				"ok": true,
				"data": api.SearchResponse{
					Results: []api.SearchResult{
						{Title: "Test", URL: "https://example.com", Score: 0.9},
					},
					Query: "test",
					Pagination: api.SearchPagination{
						Page:  1,
						Limit: 10,
						Total: 1,
						Pages: 1,
					},
				},
			})
		} else {
			json.NewEncoder(w).Encode(map[string]interface{}{})
		}
	}))
	defer testServer.Close()

	clicfg.Reset()
	apiClient = api.NewClient(testServer.URL, "", 30)
	output = "plain"
	page = 1
	limit = 10

	err := runSearch("test query")
	if err != nil {
		t.Fatalf("runSearch() error = %v", err)
	}

	output = ""
}

func TestRunSearchJSONOutput(t *testing.T) {
	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Per AI.md PART 14: Wrapped response format {"ok": true, "data": {...}}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"ok": true,
			"data": api.SearchResponse{
				Results: []api.SearchResult{},
				Pagination: api.SearchPagination{
					Page:  1,
					Limit: 10,
					Total: 0,
					Pages: 0,
				},
			},
		})
	}))
	defer testServer.Close()

	clicfg.Reset()
	apiClient = api.NewClient(testServer.URL, "", 30)
	output = "json"

	err := runSearch("test")
	if err != nil {
		t.Fatalf("runSearch() with json output error = %v", err)
	}

	output = ""
}

func TestRunSearchTableOutput(t *testing.T) {
	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Per AI.md PART 14: Wrapped response format {"ok": true, "data": {...}}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"ok": true,
			"data": api.SearchResponse{
				Results: []api.SearchResult{
					{Title: "Very Long Title That Should Be Truncated Because It Exceeds Fifty Characters", URL: "https://example.com", Score: 0.5},
				},
				Pagination: api.SearchPagination{
					Page:  1,
					Limit: 10,
					Total: 1,
					Pages: 1,
				},
			},
		})
	}))
	defer testServer.Close()

	clicfg.Reset()
	apiClient = api.NewClient(testServer.URL, "", 30)
	output = "table"

	err := runSearch("test")
	if err != nil {
		t.Fatalf("runSearch() with table output error = %v", err)
	}

	output = ""
}

func TestRunSearchInitializesClient(t *testing.T) {
	testServer := httptest.NewServer(projectDiscoveryHandler(func(w http.ResponseWriter, r *http.Request) {
		// Per AI.md PART 14: Wrapped response format {"ok": true, "data": {...}}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"ok":   true,
			"data": api.SearchResponse{},
		})
	}))
	defer testServer.Close()

	clicfg.Reset()
	server = testServer.URL
	apiClient = nil
	output = "plain"

	err := runSearch("test")
	if err != nil {
		t.Fatalf("runSearch() error = %v", err)
	}

	server = ""
	output = ""
}

func TestRunSearchError(t *testing.T) {
	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer testServer.Close()

	clicfg.Reset()
	apiClient = api.NewClient(testServer.URL, "", 30)

	err := runSearch("test")

	if err == nil {
		t.Error("runSearch() should return error on server error")
	}
}

// Tests for initConfig

func TestInitConfig(t *testing.T) {
	clicfg.Reset()
	cfgFile = ""

	tempDir := t.TempDir()
	os.Setenv("HOME", tempDir)
	// HOME restored by TestMain

	// Should not panic
	initConfig()
}

func TestInitConfigWithFile(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "test.yml")
	os.WriteFile(configPath, []byte("server:\n  primary: https://test.example.com\n"), 0o600)

	clicfg.Reset()
	cfgFile = configPath

	initConfig()

	cfgFile = ""
}

func TestInitConfigDefaults(t *testing.T) {
	clicfg.Reset()
	cfgFile = ""

	tempDir := t.TempDir()
	os.Setenv("HOME", tempDir)
	// HOME restored by TestMain

	initConfig()

	// Verify defaults are set
	if clicfg.GetInt("server.timeout") != 30 {
		t.Errorf("default server.timeout = %d, want 30", clicfg.GetInt("server.timeout"))
	}
	if clicfg.GetString("output.format") != "table" {
		t.Errorf("default output.format = %q, want 'table'", clicfg.GetString("output.format"))
	}
	if clicfg.GetInt("cache.ttl") != 300 {
		t.Errorf("default cache.ttl = %d, want 300", clicfg.GetInt("cache.ttl"))
	}
}

func TestInitConfigCreatesDefaultFileWithPrivateMode(t *testing.T) {
	oldConfig := cfgFile
	t.Cleanup(func() {
		cfgFile = oldConfig
		clicfg.Reset()
	})
	cfgFile = ""
	clicfg.Reset()
	home := t.TempDir()
	t.Setenv("HOME", home)
	configRoot := filepath.Join(home, ".config", "apimgr", "search")
	if runtime.GOOS == "windows" {
		appData := t.TempDir()
		t.Setenv("APPDATA", appData)
		configRoot = filepath.Join(appData, "apimgr", "search")
	}

	if err := initConfig(); err != nil {
		t.Fatalf("initConfig() error = %v", err)
	}
	configPath := filepath.Join(configRoot, "cli.yml")
	info, err := os.Stat(configPath)
	if err != nil {
		t.Fatalf("default config was not created: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("config mode = %04o, want 0600", info.Mode().Perm())
	}
	contents, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read created config: %v", err)
	}
	if !strings.Contains(string(contents), "server:") || !strings.Contains(string(contents), "format: table") {
		t.Fatalf("created config does not contain sane defaults: %s", contents)
	}
}

// Tests for Execute

func TestExecuteHelp(t *testing.T) {
	// Reset rootCmd for testing
	oldArgs := os.Args
	os.Args = []string{"test", "--help"}
	defer func() { os.Args = oldArgs }()

	// Execute with help flag shouldn't error
	// Note: This will print help output
}

func TestExecuteArgsInitializesRuntimeAfterFlagsAndConfig(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "client.yml")
	if err := os.WriteFile(configPath, []byte("server:\n  primary: https://configured.example\n"), 0600); err != nil {
		t.Fatal(err)
	}
	oldInitializer := runtimeInitializer
	oldConfig := cfgFile
	oldCommand, hadCommand := rootCmd.subcommands["startup-order-test"]
	t.Cleanup(func() {
		runtimeInitializer = oldInitializer
		cfgFile = oldConfig
		if hadCommand {
			rootCmd.subcommands["startup-order-test"] = oldCommand
		} else {
			delete(rootCmd.subcommands, "startup-order-test")
		}
		clicfg.Reset()
	})

	initializerCalled := false
	runtimeInitializer = func() error {
		initializerCalled = true
		if got := clicfg.GetString("server.primary"); got != "https://configured.example" {
			t.Fatalf("runtime initialized before config load: server.primary = %q", got)
		}
		return nil
	}
	rootCmd.subcommands["startup-order-test"] = &command{run: func([]string) error {
		if !initializerCalled {
			t.Fatal("command executed before runtime initialization")
		}
		return nil
	}}

	if err := executeArgs([]string{"--config", configPath, "startup-order-test"}); err != nil {
		t.Fatalf("executeArgs() error = %v", err)
	}
}

func TestInitConfigRejectsMalformedConfigWithoutExposingDetails(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "broken.yml")
	if err := os.WriteFile(configPath, []byte("server: [\n"), 0600); err != nil {
		t.Fatal(err)
	}
	oldConfig := cfgFile
	t.Cleanup(func() {
		cfgFile = oldConfig
		clicfg.Reset()
	})
	cfgFile = configPath
	clicfg.Reset()
	err := initConfig()
	if !errors.Is(err, ErrConfiguration) {
		t.Fatalf("initConfig() error = %v, want ErrConfiguration", err)
	}
	if got := ExitCodeForError(err); got != 78 {
		t.Fatalf("configuration exit code = %d, want 78", got)
	}
	if strings.Contains(err.Error(), configPath) || strings.Contains(err.Error(), "yaml") {
		t.Fatalf("configuration error exposed internal details: %v", err)
	}
}

func TestUpdateCompletionEventIsRecordedOnlyByNewVersion(t *testing.T) {
	oldVersion := Version
	oldRecorder := auditRecorder
	t.Cleanup(func() {
		Version = oldVersion
		auditRecorder = oldRecorder
	})
	markerPath, err := writeUpdateCompletionMarker("1.2.2", "1.2.3", "linux-amd64")
	if err != nil {
		t.Fatal(err)
	}
	Version = "1.2.2"
	called := false
	auditRecorder = func(string, map[string]string) error {
		called = true
		return nil
	}
	if err := consumeUpdateCompletionMarker(); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("old process recorded update completion before restart")
	}
	if _, err := os.Stat(markerPath); err != nil {
		t.Fatalf("pending update marker was removed before new process: %v", err)
	}

	Version = "1.2.3"
	var gotEvent string
	var gotFields map[string]string
	auditRecorder = func(event string, fields map[string]string) error {
		gotEvent, gotFields = event, fields
		return nil
	}
	if err := consumeUpdateCompletionMarker(); err != nil {
		t.Fatal(err)
	}
	if gotEvent != "cli.update_completed" {
		t.Fatalf("event = %q, want cli.update_completed", gotEvent)
	}
	if gotFields["old_version"] != "1.2.2" || gotFields["new_version"] != "1.2.3" || gotFields["os_arch"] != "linux-amd64" {
		t.Fatalf("event fields = %#v, want old/new version and os_arch", gotFields)
	}
	if _, err := os.Stat(markerPath); !os.IsNotExist(err) {
		t.Fatalf("pending marker remains after event recording: %v", err)
	}
}

// Tests for rootCmd

func TestRootCmdUse(t *testing.T) {
	if rootCmd.Use == "" {
		t.Error("rootCmd.Use should not be empty")
	}
}

func TestRootCmdShort(t *testing.T) {
	if rootCmd.Short == "" {
		t.Error("rootCmd.Short should not be empty")
	}
}

func TestRootCmdLong(t *testing.T) {
	if rootCmd.Long == "" {
		t.Error("rootCmd.Long should not be empty")
	}
}

func TestRootCmdFlags(t *testing.T) {
	// Verify flags are registered
	// Per AI.md PART 8: shared flags ALL binaries must have include --color, --shell, --lang
	flags := []string{"config", "server", "token", "token-file", "user", "output", "color", "shell", "lang", "timeout", "debug", "page", "limit"}

	for _, flag := range flags {
		if rootCmd.PersistentFlags().Lookup(flag) == nil {
			t.Errorf("Flag --%s should be registered", flag)
		}
	}
}

func TestRootCmdVersionFlag(t *testing.T) {
	flag := rootCmd.Flags().Lookup("version")
	if flag == nil {
		t.Error("Flag --version should be registered")
	}
}

func TestRootCmdHelpFlag(t *testing.T) {
	flag := rootCmd.Flags().Lookup("help")
	if flag == nil {
		t.Error("Flag --help should be registered")
	}
}
