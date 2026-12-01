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

// TestSyncToLocalConfigEmptyPath verifies syncToLocalConfig errors when configPath is empty.
func TestSyncToLocalConfigEmptyPath(t *testing.T) {
	cfg := DefaultServerConfig()
	cs := NewConfigSync(cfg, "")

	err := cs.syncToLocalConfig()
	if err == nil {
		t.Error("syncToLocalConfig() with empty configPath should return error")
	}
}

// TestSyncToLocalConfigUnwritablePath verifies syncToLocalConfig errors when the path is a directory.
func TestSyncToLocalConfigUnwritablePath(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "sync-unwritable-*")
	if err != nil {
		t.Fatalf("MkdirTemp() error = %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create a directory at the config path location — os.WriteFile on a directory fails
	dirPath := tmpDir + "/server.yml"
	if err := os.MkdirAll(dirPath, 0755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	cfg := DefaultServerConfig()
	cs := NewConfigSync(cfg, dirPath)

	err = cs.syncToLocalConfig()
	if err == nil {
		t.Error("syncToLocalConfig() with directory target path should return error")
	}
}
