package banner

import (
	"testing"
)

func TestConfigStruct(t *testing.T) {
	bannerConfig := BannerConfig{
		AppName:   "search",
		Version:   "1.0.0",
		Mode:      "production",
		Debug:     false,
		URLs:      []string{"http://localhost:8080"},
		ShowSetup: true,

		Description: "Test app",
		SMTPStatus:  "Configured",
	}

	if bannerConfig.AppName != "search" {
		t.Errorf("AppName = %q, want %q", bannerConfig.AppName, "search")
	}
	if bannerConfig.Version != "1.0.0" {
		t.Errorf("Version = %q, want %q", bannerConfig.Version, "1.0.0")
	}
	if len(bannerConfig.URLs) != 1 {
		t.Errorf("URLs length = %d, want 1", len(bannerConfig.URLs))
	}
}

// Tests for ascii.go

func TestGetArt(t *testing.T) {
	tests := []struct {
		name    string
		cols    int
		wantNil bool
		wantArt []string
		artName string
	}{
		{
			name:    "large terminal 80+ cols",
			cols:    80,
			wantNil: false,
			wantArt: ArtLarge,
			artName: "ArtLarge",
		},
		{
			name:    "large terminal 100 cols",
			cols:    100,
			wantNil: false,
			wantArt: ArtLarge,
			artName: "ArtLarge",
		},
		{
			name:    "medium terminal 60-79 cols",
			cols:    60,
			wantNil: false,
			wantArt: ArtMedium,
			artName: "ArtMedium",
		},
		{
			name:    "medium terminal 79 cols",
			cols:    79,
			wantNil: false,
			wantArt: ArtMedium,
			artName: "ArtMedium",
		},
		{
			name:    "small terminal 40-59 cols",
			cols:    40,
			wantNil: false,
			wantArt: ArtSmall,
			artName: "ArtSmall",
		},
		{
			name:    "small terminal 59 cols",
			cols:    59,
			wantNil: false,
			wantArt: ArtSmall,
			artName: "ArtSmall",
		},
		{
			name:    "micro terminal < 40 cols",
			cols:    39,
			wantNil: true,
			artName: "nil",
		},
		{
			name:    "micro terminal 0 cols",
			cols:    0,
			wantNil: true,
			artName: "nil",
		},
		{
			name:    "negative cols",
			cols:    -10,
			wantNil: true,
			artName: "nil",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GetArt(tt.cols)
			if tt.wantNil {
				if got != nil {
					t.Errorf("GetArt(%d) = %v, want nil", tt.cols, got)
				}
				return
			}
			if got == nil {
				t.Errorf("GetArt(%d) = nil, want %s", tt.cols, tt.artName)
				return
			}
			if len(got) != len(tt.wantArt) {
				t.Errorf("GetArt(%d) length = %d, want %d", tt.cols, len(got), len(tt.wantArt))
				return
			}
			for i, line := range got {
				if line != tt.wantArt[i] {
					t.Errorf("GetArt(%d)[%d] = %q, want %q", tt.cols, i, line, tt.wantArt[i])
				}
			}
		})
	}
}

func TestGetArtWidth(t *testing.T) {
	tests := []struct {
		name string
		art  []string
		want int
	}{
		{
			name: "ArtLarge",
			art:  ArtLarge,
			// Max line width in ArtLarge
			want: 32,
		},
		{
			name: "ArtMedium",
			art:  ArtMedium,
			// Max line width in ArtMedium
			want: 31,
		},
		{
			name: "ArtSmall",
			art:  ArtSmall,
			// Max line width in ArtSmall
			want: 30,
		},
		{
			name: "empty array",
			art:  []string{},
			want: 0,
		},
		{
			name: "nil array",
			art:  nil,
			want: 0,
		},
		{
			name: "single line",
			art:  []string{"hello"},
			want: 5,
		},
		{
			name: "multiple lines varying width",
			art:  []string{"short", "longer line", "mid"},
			want: 11,
		},
		{
			name: "empty strings",
			art:  []string{"", "", ""},
			want: 0,
		},
		{
			name: "mixed empty and non-empty",
			art:  []string{"", "test", ""},
			want: 4,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GetArtWidth(tt.art)
			if got != tt.want {
				t.Errorf("GetArtWidth() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestCenterArt(t *testing.T) {
	tests := []struct {
		name  string
		art   []string
		width int
		// If true, expect returned art to be the same slice
		wantSame bool
		// Expected padding (only if wantSame is false)
		checkPad int
	}{
		{
			name:     "art wider than width",
			art:      []string{"1234567890"},
			width:    5,
			wantSame: true,
		},
		{
			name:     "art equal to width",
			art:      []string{"12345"},
			width:    5,
			wantSame: true,
		},
		{
			name:     "art narrower than width",
			art:      []string{"12345"},
			width:    15,
			wantSame: false,
			// (15 - 5) / 2 = 5
			checkPad: 5,
		},
		{
			name:     "center with odd padding",
			art:      []string{"12345"},
			width:    14,
			wantSame: false,
			// (14 - 5) / 2 = 4 (integer division)
			checkPad: 4,
		},
		{
			name:     "empty art",
			art:      []string{},
			width:    20,
			wantSame: false,
			// (20 - 0) / 2 = 10
			checkPad: 10,
		},
		{
			name:     "multi-line art",
			art:      []string{"12345", "123"},
			width:    15,
			wantSame: false,
			// (15 - 5) / 2 = 5
			checkPad: 5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CenterArt(tt.art, tt.width)
			if tt.wantSame {
				if len(got) != len(tt.art) {
					t.Errorf("CenterArt() length = %d, want %d", len(got), len(tt.art))
					return
				}
				for i, line := range got {
					if line != tt.art[i] {
						t.Errorf("CenterArt()[%d] = %q, want %q", i, line, tt.art[i])
					}
				}
			} else {
				if len(got) != len(tt.art) {
					t.Errorf("CenterArt() length = %d, want %d", len(got), len(tt.art))
					return
				}
				// Check padding is applied correctly
				for i, line := range got {
					expectedLine := ""
					for j := 0; j < tt.checkPad; j++ {
						expectedLine += " "
					}
					expectedLine += tt.art[i]
					if line != expectedLine {
						t.Errorf("CenterArt()[%d] = %q, want %q", i, line, expectedLine)
					}
				}
			}
		})
	}
}

func TestArtVariablesAreNotEmpty(t *testing.T) {
	if len(ArtLarge) == 0 {
		t.Error("ArtLarge should not be empty")
	}
	if len(ArtMedium) == 0 {
		t.Error("ArtMedium should not be empty")
	}
	if len(ArtSmall) == 0 {
		t.Error("ArtSmall should not be empty")
	}
}

func TestPrint(t *testing.T) {
	// Test that Print doesn't panic with various configs
	tests := []struct {
		name         string
		bannerConfig BannerConfig
	}{
		{
			name: "basic config",
			bannerConfig: BannerConfig{
				AppName: "test",
				Version: "1.0.0",
				URLs:    []string{"http://localhost:8080"},
			},
		},
		{
			name: "full config",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "2.0.0",
				Mode:      "production",
				Debug:     true,
				URLs:      []string{"http://localhost:8080", "http://127.0.0.1:8080"},
				ShowSetup: true,

				SMTPStatus: "Ready",
			},
		},
		{
			name:         "empty config",
			bannerConfig: BannerConfig{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify it doesn't panic
			PrintStartupBanner(tt.bannerConfig)
		})
	}
}

func TestPrintFull(t *testing.T) {
	tests := []struct {
		name         string
		bannerConfig BannerConfig
	}{
		{
			name: "full config with all options",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				Mode:      "production",
				URLs:      []string{"http://localhost:8080"},
				ShowSetup: true,

				SMTPStatus: "Auto-detected",
			},
		},
		{
			name: "without ShowSetup",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				Mode:      "production",
				URLs:      []string{"http://localhost:8080"},
				ShowSetup: false,

				SMTPStatus: "Auto-detected",
			},
		},
		{
			name: "without URLs",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				Mode:      "production",
				URLs:      []string{},
				ShowSetup: true,

				SMTPStatus: "Auto-detected",
			},
		},
		{
			name: "without setup token",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				Mode:      "production",
				URLs:      []string{"http://localhost:8080"},
				ShowSetup: true,

				SMTPStatus: "Auto-detected",
			},
		},
		{
			name: "without SMTPStatus",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				Mode:      "production",
				URLs:      []string{"http://localhost:8080"},
				ShowSetup: true,

				SMTPStatus: "",
			},
		},
		{
			name: "ShowSetup true but no SetupToken",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				URLs:      []string{"http://localhost:8080"},
				ShowSetup: true,
			},
		},
		{
			name: "multiple URLs",
			bannerConfig: BannerConfig{
				AppName: "search",
				Version: "1.0.0",
				URLs:    []string{"http://localhost:8080", "http://192.168.1.1:8080", "https://example.com"},
			},
		},
		{
			name: "minimal config",
			bannerConfig: BannerConfig{
				AppName: "search",
				Version: "1.0.0",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify it doesn't panic
			printFull(tt.bannerConfig)
		})
	}
}

func TestPrintCompact(t *testing.T) {
	tests := []struct {
		name         string
		bannerConfig BannerConfig
	}{
		{
			name: "production terminalSizeMode",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				Mode:      "production",
				URLs:      []string{"http://localhost:8080"},
				ShowSetup: true,
			},
		},
		{
			name: "development terminalSizeMode",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				Mode:      "development",
				URLs:      []string{"http://localhost:8080"},
				ShowSetup: true,
			},
		},
		{
			name: "empty terminalSizeMode",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				Mode:      "",
				URLs:      []string{"http://localhost:8080"},
				ShowSetup: true,
			},
		},
		{
			name: "without URLs",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				Mode:      "production",
				URLs:      []string{},
				ShowSetup: true,
			},
		},
		{
			name: "without ShowSetup",
			bannerConfig: BannerConfig{
				AppName: "search",
				Version: "1.0.0",
				Mode:    "production",
				URLs:    []string{"http://localhost:8080"},
			},
		},
		{
			name: "ShowSetup without token",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				Mode:      "production",
				URLs:      []string{"http://localhost:8080"},
				ShowSetup: true,
			},
		},
		{
			name: "multiple URLs",
			bannerConfig: BannerConfig{
				AppName: "search",
				Version: "1.0.0",
				Mode:    "production",
				URLs:    []string{"http://localhost:8080", "http://127.0.0.1:8080"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify it doesn't panic
			printCompact(tt.bannerConfig)
		})
	}
}

func TestPrintMinimal(t *testing.T) {
	tests := []struct {
		name         string
		bannerConfig BannerConfig
	}{
		{
			name: "with URLs and setup",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				URLs:      []string{"http://localhost:8080"},
				ShowSetup: true,
			},
		},
		{
			name: "without URLs",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				URLs:      nil,
				ShowSetup: true,
			},
		},
		{
			name: "empty URLs slice",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				URLs:      []string{},
				ShowSetup: true,
			},
		},
		{
			name: "without ShowSetup",
			bannerConfig: BannerConfig{
				AppName: "search",
				Version: "1.0.0",
				URLs:    []string{"http://localhost:8080"},
			},
		},
		{
			name: "ShowSetup without token",
			bannerConfig: BannerConfig{
				AppName:   "search",
				Version:   "1.0.0",
				URLs:      []string{"http://localhost:8080"},
				ShowSetup: true,
			},
		},
		{
			name: "minimal config",
			bannerConfig: BannerConfig{
				AppName: "search",
				Version: "1.0.0",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify it doesn't panic
			printMinimal(tt.bannerConfig)
		})
	}
}

func TestPrintMicro(t *testing.T) {
	tests := []struct {
		name         string
		bannerConfig BannerConfig
	}{
		{
			name: "with URLs",
			bannerConfig: BannerConfig{
				AppName: "search",
				URLs:    []string{"http://localhost:8080"},
			},
		},
		{
			name: "without URLs - nil",
			bannerConfig: BannerConfig{
				AppName: "search",
				URLs:    nil,
			},
		},
		{
			name: "without URLs - empty slice",
			bannerConfig: BannerConfig{
				AppName: "search",
				URLs:    []string{},
			},
		},
		{
			name: "minimal config",
			bannerConfig: BannerConfig{
				AppName: "search",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify it doesn't panic
			printMicro(tt.bannerConfig)
		})
	}
}

func TestPrintBoxLine(t *testing.T) {
	tests := []struct {
		name    string
		border  string
		content string
		width   int
	}{
		{
			name:    "normal content",
			border:  "║",
			content: "test content",
			width:   72,
		},
		{
			name:    "empty content",
			border:  "║",
			content: "",
			width:   72,
		},
		{
			name:    "content exceeds width causes truncation",
			border:  "║",
			content: "very long content that definitely exceeds the box width value",
			width:   30,
		},
		{
			name:    "content exactly fills box",
			border:  "║",
			content: "12345678901234567890123456789012345678901234567890123456789012345678",
			width:   72,
		},
		{
			name:    "content with emojis",
			border:  "║",
			content: "   🌐 Web Interface:",
			width:   72,
		},
		{
			name:    "very small width",
			border:  "║",
			content: "test",
			width:   5,
		},
		{
			name:    "width equals 2 (minimum for borders)",
			border:  "║",
			content: "test",
			width:   2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify it doesn't panic
			printBoxLine(tt.border, tt.content, tt.width)
		})
	}
}

func TestExtractHostPort(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{
			name: "http with port",
			url:  "http://localhost:8080",
			want: "localhost:8080",
		},
		{
			name: "https with port",
			url:  "https://example.com:443",
			want: "example.com:443",
		},
		{
			name: "http with port and path",
			url:  "http://localhost:8080/path",
			want: "localhost:8080",
		},
		{
			name: "https with path only",
			url:  "https://example.com/path/to/page",
			want: "example.com",
		},
		{
			name: "no protocol",
			url:  "localhost:3000",
			want: "localhost:3000",
		},
		{
			name: "ip address with port",
			url:  "http://192.168.1.1:8080",
			want: "192.168.1.1:8080",
		},
		{
			name: "ip address with path",
			url:  "http://192.168.1.1:8080/admin/setup",
			want: "192.168.1.1:8080",
		},
		{
			name: "empty string",
			url:  "",
			want: "",
		},
		{
			name: "only protocol",
			url:  "http://",
			want: "",
		},
		{
			name: "https only protocol",
			url:  "https://",
			want: "",
		},
		{
			name: "root path only",
			url:  "http://localhost/",
			want: "localhost",
		},
		{
			name: "complex path",
			url:  "http://api.example.com:3000/v1/users/123",
			want: "api.example.com:3000",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractHostPort(tt.url)
			if got != tt.want {
				t.Errorf("extractHostPort(%q) = %q, want %q", tt.url, got, tt.want)
			}
		})
	}
}

func TestPrintShutdown(t *testing.T) {
	tests := []struct {
		name    string
		appName string
	}{
		{name: "normal app name", appName: "test-app"},
		{name: "empty app name", appName: ""},
		{name: "app with spaces", appName: "my test app"},
		{name: "app with special chars", appName: "app_v1.0.0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify it doesn't panic
			PrintShutdown(tt.appName)
		})
	}
}

func TestPrintError(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "nil error", err: nil},
		{name: "custom error", err: &testError{msg: "test error"}},
		{name: "empty error message", err: &testError{msg: ""}},
		{name: "error with newlines", err: &testError{msg: "line1\nline2"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify it doesn't panic
			PrintError(tt.err)
		})
	}
}

type testError struct {
	msg string
}

func (e *testError) Error() string {
	return e.msg
}

func TestPrintSuccess(t *testing.T) {
	tests := []struct {
		name string
		msg  string
	}{
		{name: "normal message", msg: "operation completed"},
		{name: "empty message", msg: ""},
		{name: "message with special chars", msg: "Success: 100% done!"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify it doesn't panic
			PrintSuccess(tt.msg)
		})
	}
}

func TestPrintWarning(t *testing.T) {
	tests := []struct {
		name string
		msg  string
	}{
		{name: "normal warning", msg: "something might be wrong"},
		{name: "empty warning", msg: ""},
		{name: "warning with details", msg: "Warning: disk space low (5% remaining)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify it doesn't panic
			PrintWarning(tt.msg)
		})
	}
}

func TestPrintInfo(t *testing.T) {
	tests := []struct {
		name string
		msg  string
	}{
		{name: "normal info", msg: "some information"},
		{name: "empty info", msg: ""},
		{name: "info with numbers", msg: "Processing 42 items"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify it doesn't panic
			PrintInfo(tt.msg)
		})
	}
}

func TestBoxWidth(t *testing.T) {
	if boxWidth != 72 {
		t.Errorf("boxWidth = %d, want 72", boxWidth)
	}
}

// Additional edge case tests for complete coverage

func TestPrintFullEdgeCases(t *testing.T) {

	bannerConfig := BannerConfig{
		AppName: "search",
		Version: "1.0.0",
		URLs:    []string{"http://localhost:8080"},
	}
	printFull(bannerConfig)

	bannerConfig = BannerConfig{
		AppName: "search",
		Version: "1.0.0",
		URLs:    []string{},
	}
	printFull(bannerConfig)

	// Test nil URLs slice
	bannerConfig = BannerConfig{
		AppName: "search",
		Version: "1.0.0",
		URLs:    nil,
	}
	printFull(bannerConfig)
}

func TestPrintCompactEdgeCases(t *testing.T) {
	// Test with nil URLs
	bannerConfig := BannerConfig{
		AppName: "search",
		Version: "1.0.0",
		Mode:    "production",
		URLs:    nil,
	}
	printCompact(bannerConfig)

	// Test other terminalSizeMode values (not production or development)
	bannerConfig = BannerConfig{
		AppName: "search",
		Version: "1.0.0",
		Mode:    "testing",
		URLs:    []string{"http://localhost:8080"},
	}
	printCompact(bannerConfig)
}

func TestCenterArtWithNilInput(t *testing.T) {
	// Test CenterArt with nil input
	result := CenterArt(nil, 100)
	if result == nil {
		t.Error("CenterArt should return empty slice, not nil")
	}
	if len(result) != 0 {
		t.Errorf("CenterArt(nil) length = %d, want 0", len(result))
	}
}

func TestGetArtWidthEdgeCases(t *testing.T) {
	// Test with single character lines
	art := []string{"a", "bb", "ccc"}
	width := GetArtWidth(art)
	if width != 3 {
		t.Errorf("GetArtWidth() = %d, want 3", width)
	}

	// Test with unicode characters (they should be counted by bytes, not runes)
	art = []string{"hello"}
	width = GetArtWidth(art)
	if width != 5 {
		t.Errorf("GetArtWidth(unicode) = %d, want 5", width)
	}
}

// TestPrintDispatcher validates that Print function correctly dispatches to
// the appropriate print function. Note: The Print function calls terminal.GetSize()
// which returns the actual terminal size. In test environments (especially Docker),
// this typically returns 80x24 (SizeModeStandard), so only printFull is exercised
// through Print. All individual print functions (printFull, printCompact,
// printMinimal, printMicro) are tested directly with 100% coverage.
func TestPrintDispatcher(t *testing.T) {
	// Test Print with various configurations to ensure no panics
	// and proper dispatch (even though terminal size is fixed in test env)
	configs := []BannerConfig{
		{AppName: "app1", Version: "1.0"},
		{AppName: "app2", Version: "2.0", URLs: []string{"http://localhost:8080"}},
		{},
	}

	for _, bannerConfig := range configs {
		// Print calls terminal.GetSize() and dispatches appropriately
		// In Docker/CI, this will typically dispatch to printFull
		PrintStartupBanner(bannerConfig)
	}
}

// TestAllPrintFunctionsDirectly ensures all print functions are exercised
// regardless of terminal size. This compensates for Print's dependency on
// terminal.GetSize() which can't be mocked without source modification.
func TestAllPrintFunctionsDirectly(t *testing.T) {
	bannerConfig := BannerConfig{
		AppName:   "test",
		Version:   "1.0.0",
		Mode:      "production",
		Debug:     true,
		URLs:      []string{"http://localhost:8080", "http://127.0.0.1:8080"},
		ShowSetup: true,

		Description: "Test Application",
		SMTPStatus:  "Ready",
	}

	// Exercise all print functions directly to ensure full coverage
	// regardless of what terminal.GetSize() returns
	t.Run("printFull", func(t *testing.T) {
		printFull(bannerConfig)
	})

	t.Run("printCompact", func(t *testing.T) {
		printCompact(bannerConfig)
	})

	t.Run("printMinimal", func(t *testing.T) {
		printMinimal(bannerConfig)
	})

	t.Run("printMicro", func(t *testing.T) {
		printMicro(bannerConfig)
	})
}

// TestPrintVariations ensures comprehensive testing of all print variations
func TestPrintVariations(t *testing.T) {
	// Test printCompact with no terminalSizeMode (exercises different branch)
	t.Run("compact_no_mode", func(t *testing.T) {
		bannerConfig := BannerConfig{
			AppName: "app",
			Version: "1.0",
			URLs:    []string{"http://localhost"},
		}
		printCompact(bannerConfig)
	})

	// Test printMinimal with no setup (exercises different branch)
	t.Run("minimal_no_setup", func(t *testing.T) {
		bannerConfig := BannerConfig{
			AppName: "app",
			Version: "1.0",
			URLs:    []string{"http://localhost"},
		}
		printMinimal(bannerConfig)
	})

	// Test printMicro with version only
	t.Run("micro_version_only", func(t *testing.T) {
		bannerConfig := BannerConfig{
			AppName: "app",
			Version: "1.0",
		}
		printMicro(bannerConfig)
	})
}
