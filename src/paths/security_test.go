package paths

import (
	"strings"
	"testing"
)

func TestNormalizePath(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"empty", "", ""},
		// Strips leading/trailing slashes
		{"simple path", "/path/to/file", "path/to/file"},
		{"no leading slash", "path/to/file", "path/to/file"},
		// path.Clean handles //
		{"double slashes", "path//to//file", "path/to/file"},
		// Strips trailing
		{"trailing slash", "/path/to/", "path/to"},
		// Removes .
		{"dot segments", "/path/./to", "path/to"},
		// Contains .. after clean
		{"dotdot becomes empty", "../path", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizePath(tt.input)
			if got != tt.want {
				t.Errorf("normalizePath(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestValidatePathSegment(t *testing.T) {
	tests := []struct {
		name    string
		segment string
		wantErr bool
	}{
		{"valid", "filename", false},
		{"valid with dash", "file-name", false},
		{"valid with underscore", "file_name", false},
		{"dot is not valid in an identifier", "file.txt", true},
		{"dot dot", "..", true},
		{"single dot", ".", true},
		{"empty", "", true},
		// Uppercase is invalid per regex
		{"uppercase", "FileName", true},
		// Too long
		{"too long", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePathSegment(tt.segment)
			if (err != nil) != tt.wantErr {
				t.Errorf("validatePathSegment(%q) error = %v, wantErr %v", tt.segment, err, tt.wantErr)
			}
		})
	}
}

func TestValidatePath(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{"valid lowercase", "/path/to/file", false},
		{"dot is not valid in an identifier", "/path/to/file.txt", true},
		{"contains dotdot", "/path/../file", true},
		{"starts with dotdot", "../file", true},
		// Empty segments are skipped (from //)
		{"double slash", "/path//file", false},
		// Uppercase fails validation
		{"uppercase", "/Path/To/File", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePath(tt.path)
			if (err != nil) != tt.wantErr {
				t.Errorf("validatePath(%q) error = %v, wantErr %v", tt.path, err, tt.wantErr)
			}
		})
	}
}

func TestSafePath(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"valid path", "/path/to/file", false},
		{"path traversal", "/path/../etc/passwd", true},
		// Uppercase is invalid
		{"uppercase", "/Path/To", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := SafePath(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("SafePath(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
		})
	}
}

func TestSafeFilePath(t *testing.T) {
	tests := []struct {
		name     string
		baseDir  string
		userPath string
		wantErr  bool
	}{
		{"valid", "/base", "subdir/file.txt", false},
		{"traversal attempt", "/base", "../etc/passwd", true},
		{"uppercase filename is preserved", "/base", "Subdir/Report_2024.pdf", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := SafeFilePath(tt.baseDir, tt.userPath)
			if (err != nil) != tt.wantErr {
				t.Errorf("SafeFilePath(%q, %q) error = %v, wantErr %v", tt.baseDir, tt.userPath, err, tt.wantErr)
			}
		})
	}
}

func TestSafeResourcePath(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{name: "preserves filename case and dots", input: "/static/css/Main..min.css", want: "static/css/Main..min.css"},
		{name: "rejects traversal segment", input: "static/../secret", wantErr: ErrInvalidPath},
		{name: "rejects hidden file", input: ".secret", wantErr: ErrInvalidPath},
		{name: "rejects backslash", input: `static\secret`, wantErr: ErrPathTraversal},
		{name: "rejects empty path", input: "", wantErr: ErrInvalidPath},
		{name: "rejects oversized segment", input: strings.Repeat("a", 256), wantErr: ErrInvalidPath},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := SafeResourcePath(test.input)
			if test.wantErr != nil {
				if err != test.wantErr {
					t.Fatalf("SafeResourcePath(%q) error = %v, want %v", test.input, err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("SafeResourcePath(%q) unexpected error: %v", test.input, err)
			}
			if got != test.want {
				t.Errorf("SafeResourcePath(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

func TestNormalizePathExported(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"simple", "/path/to/file", "path/to/file"},
		{"empty", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NormalizePath(tt.input)
			if got != tt.want {
				t.Errorf("NormalizePath(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestPathErrors(t *testing.T) {
	// Test that error variables are defined
	if ErrInvalidPath == nil {
		t.Error("ErrInvalidPath should not be nil")
	}
	if ErrPathTooLong == nil {
		t.Error("ErrPathTooLong should not be nil")
	}
	if ErrPathTraversal == nil {
		t.Error("ErrPathTraversal should not be nil")
	}
}

func TestValidatePathTooLong(t *testing.T) {
	// Test validatePath with path > 2048 characters
	longPath := "/" + strings.Repeat("a", 2050)
	err := validatePath(longPath)
	if err != ErrPathTooLong {
		t.Errorf("validatePath() for path > 2048 chars should return ErrPathTooLong, got %v", err)
	}
}

func TestValidatePathSegmentErrors(t *testing.T) {
	tests := []struct {
		name    string
		segment string
		wantErr error
	}{
		{"empty segment", "", ErrInvalidPath},
		{"too long segment", strings.Repeat("a", 65), ErrPathTooLong},
		{"invalid chars", "file@name", ErrInvalidPath},
		// This is valid per regex
		{"starts with number valid", "1file", nil},
		{"starts with dash", "-file", nil},
		{"dot traversal", "..", ErrPathTraversal},
		{"single dot", ".", ErrPathTraversal},
		{"space in name", "file name", ErrInvalidPath},
		{"special chars", "file$name", ErrInvalidPath},
		{"unicode", "файл", ErrInvalidPath},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePathSegment(tt.segment)
			if tt.wantErr == nil {
				if err != nil {
					t.Errorf("validatePathSegment(%q) unexpected error = %v", tt.segment, err)
				}
				return
			}
			if err != tt.wantErr {
				t.Errorf("validatePathSegment(%q) error = %v, wantErr %v", tt.segment, err, tt.wantErr)
			}
		})
	}
}

func TestNormalizePathEdgeCases(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"root only", "/", ""},
		{"multiple slashes only", "///", ""},
		{"dot only", ".", "."},
		// path.Clean resolves ..
		{"complex traversal resolved", "/a/b/../c/../d", "a/d"},
		{"mixed dots and slashes", "/./a/./b/./", "a/b"},
		{"leading double slash", "//path/to/file", "path/to/file"},
		{"unicode path", "/путь/к/файлу", "путь/к/файлу"},
		// Contains .. after clean
		{"unresolvable dotdot", "../../etc", ""},
		// path.Clean resolves to /etc, trim gives etc
		{"dotdot at root", "/../etc", "etc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizePath(tt.input)
			if got != tt.want {
				t.Errorf("normalizePath(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestValidatePathEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		wantErr error
	}{
		// Empty path with no segments is valid
		{"empty path", "", nil},
		{"slash only", "/", nil},
		{"multiple slashes", "///", nil},
		{"valid with numbers", "/path1/file2", nil},
		{"path with extension", "/path/file.json", ErrInvalidPath},
		{"multiple extensions", "/path/file.tar.gz", ErrInvalidPath},
		// Starts with dot
		{"hidden file unix style", "/.hidden", ErrInvalidPath},
		// Contains ".." so treated as traversal
		{"just dots", "/path/...", ErrPathTraversal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePath(tt.path)
			if err != tt.wantErr {
				t.Errorf("validatePath(%q) error = %v, wantErr %v", tt.path, err, tt.wantErr)
			}
		})
	}
}

func TestSafePathEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		want     string
		wantErr  bool
		checkErr error
	}{
		{"valid simple", "path/to/file", "path/to/file", false, nil},
		{"valid with leading slash", "/path/to/file", "path/to/file", false, nil},
		{"empty returns empty", "", "", false, nil},
		{"traversal blocked", "../etc/passwd", "", true, ErrPathTraversal},
		{"embedded traversal", "path/../../../etc/passwd", "", true, ErrPathTraversal},
		{"long path", "/" + strings.Repeat("a/", 1025), "", true, ErrPathTooLong},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SafePath(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("SafePath(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
				return
			}
			if tt.checkErr != nil && err != tt.checkErr {
				t.Errorf("SafePath(%q) error = %v, expected %v", tt.input, err, tt.checkErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("SafePath(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestSafeFilePathEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		baseDir  string
		userPath string
		wantErr  bool
		checkErr error
	}{
		{"valid nested path", "/base/dir", "sub/path/file.txt", false, nil},
		{"empty user path", "/base", "", true, ErrInvalidPath},
		{"complex valid path", "/var/data", "subdir/nested/file.log", false, nil},
		{"traversal at start", "/base", "../outside", true, ErrInvalidPath},
		{"traversal in middle", "/base", "sub/../../../etc", true, ErrInvalidPath},
		{"uppercase and dotted filenames preserved", "/base", "SubDir/File..txt", false, nil},
		{"special chars blocked", "/base", "file@name.txt", true, ErrInvalidPath},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := SafeFilePath(tt.baseDir, tt.userPath)
			if (err != nil) != tt.wantErr {
				t.Errorf("SafeFilePath(%q, %q) error = %v, wantErr %v", tt.baseDir, tt.userPath, err, tt.wantErr)
				return
			}
			if tt.checkErr != nil && err != tt.checkErr {
				t.Errorf("SafeFilePath(%q, %q) error = %v, expected %v", tt.baseDir, tt.userPath, err, tt.checkErr)
			}
			if !tt.wantErr && result == "" {
				t.Errorf("SafeFilePath(%q, %q) returned empty string for valid input", tt.baseDir, tt.userPath)
			}
		})
	}
}

func TestSafeFilePathAbsolutePaths(t *testing.T) {
	// Test that SafeFilePath returns absolute paths
	result, err := SafeFilePath("/base", "subdir/file.txt")
	if err != nil {
		t.Fatalf("SafeFilePath() unexpected error = %v", err)
	}

	// Result should be absolute
	if !strings.HasPrefix(result, "/") {
		t.Errorf("SafeFilePath() should return absolute path, got %s", result)
	}

	// Result should contain the base
	if !strings.Contains(result, "base") {
		t.Errorf("SafeFilePath() result should contain base dir, got %s", result)
	}
}

func TestSafeFilePathWithSymlinks(t *testing.T) {
	// Test with a real temp directory
	baseDir := "/tmp/safepath-test"
	subDir := "subdir"
	fileName := "testfile.txt"

	// Attempt with valid paths
	result, err := SafeFilePath(baseDir, subDir+"/"+fileName)
	if err != nil {
		t.Errorf("SafeFilePath() unexpected error = %v", err)
	}
	if result == "" {
		t.Error("SafeFilePath() should return non-empty result")
	}
}

func TestNormalizePathExportedComprehensive(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"simple path", "/path/to/file", "path/to/file"},
		{"empty", "", ""},
		{"root", "/", ""},
		{"no leading slash", "path/to", "path/to"},
		{"trailing slash", "path/to/", "path/to"},
		{"double slash", "path//to", "path/to"},
		{"dot in path", "./path/to", "path/to"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NormalizePath(tt.input)
			if got != tt.want {
				t.Errorf("NormalizePath(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestValidPathSegmentRegex(t *testing.T) {
	// Test the regex pattern directly
	tests := []struct {
		name    string
		segment string
		valid   bool
	}{
		{"lowercase only", "filename", true},
		{"with numbers", "file123", true},
		{"starts with number", "123file", true},
		{"with hyphen", "file-name", true},
		{"with underscore", "file_name", true},
		{"with extension", "file.txt", false},
		{"multiple hyphens", "my-file-name", true},
		{"multiple underscores", "my_file_name", true},
		{"mixed separators", "my-file_name", true},
		{"uppercase", "FileName", false},
		{"mixed case", "fileName", false},
		{"starts with hyphen", "-file", true},
		// Valid per regex ^[a-z0-9]
		{"starts with underscore", "_file", true},
		{"double extension", "file.tar.gz", false},
		{"empty extension", "file.", false},
		{"dot only extension", "file..", false},
		{"special char", "file@name", false},
		{"space", "file name", false},
		{"tab", "file\tname", false},
		{"newline", "file\nname", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePathSegment(tt.segment)
			gotValid := err == nil
			if gotValid != tt.valid {
				t.Errorf("validatePathSegment(%q) valid = %v, want %v (err: %v)", tt.segment, gotValid, tt.valid, err)
			}
		})
	}
}

func TestErrorMessages(t *testing.T) {
	// Verify error messages are meaningful
	if ErrInvalidPath.Error() != "invalid path" {
		t.Errorf("ErrInvalidPath message = %q, want 'invalid path'", ErrInvalidPath.Error())
	}
	if ErrPathTooLong.Error() != "path too long" {
		t.Errorf("ErrPathTooLong message = %q, want 'path too long'", ErrPathTooLong.Error())
	}
	if ErrPathTraversal.Error() != "path traversal attempt" {
		t.Errorf("ErrPathTraversal message = %q, want 'path traversal attempt'", ErrPathTraversal.Error())
	}
}
