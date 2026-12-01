package config

import (
	"os"
	"testing"
)

// TestEnsureSensitiveFileSuccess verifies EnsureSensitiveFile works on an existing file.
func TestEnsureSensitiveFileSuccess(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "sensitive-file-test-*")
	if err != nil {
		t.Fatalf("MkdirTemp() error = %v", err)
	}
	defer os.RemoveAll(tmpDir)

	path := tmpDir + "/secret.key"
	if err := os.WriteFile(path, []byte("secret"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if err := EnsureSensitiveFile(path); err != nil {
		t.Errorf("EnsureSensitiveFile() error = %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}

	// Permissions should be 0600 (sensitive)
	if info.Mode().Perm() != GetSensitiveFilePermissions() {
		t.Errorf("permissions = %v, want %v", info.Mode().Perm(), GetSensitiveFilePermissions())
	}
}

// TestEnsureSensitiveFileNonExistent verifies EnsureSensitiveFile errors on missing file.
func TestEnsureSensitiveFileNonExistent(t *testing.T) {
	err := EnsureSensitiveFile("/nonexistent/path/to/file.key")
	if err == nil {
		t.Error("EnsureSensitiveFile() on nonexistent file should return error")
	}
}
