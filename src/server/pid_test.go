package server

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestSameExecutableNameUsesExactRenamedBinary(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable() error = %v", err)
	}
	if !sameExecutableName(executable) {
		t.Fatalf("sameExecutableName(%q) = false", executable)
	}
	if sameExecutableName(executable + "-cli") {
		t.Fatalf("sameExecutableName(%q) = true for a different binary", executable+"-cli")
	}
	if sameExecutableName(filepath.Join(filepath.Dir(executable), ownExeName()+"-cli")) {
		t.Fatal("a similarly named CLI binary matched the server executable")
	}
}

func TestReadPIDFileStatusIsReadOnlyAndChecksExecutableIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.pid")
	content := []byte(strconv.Itoa(os.Getpid()))
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatalf("write PID file: %v", err)
	}
	running, pid, err := ReadPIDFileStatus(path)
	if err != nil {
		t.Fatalf("ReadPIDFileStatus() error = %v", err)
	}
	if !running || pid != os.Getpid() {
		t.Fatalf("ReadPIDFileStatus() = (%v, %d), want (true, %d)", running, pid, os.Getpid())
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != string(content) {
		t.Fatalf("read-only PID inspection changed the file: data=%q error=%v", data, err)
	}

	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatalf("write invalid PID: %v", err)
	}
	running, pid, err = ReadPIDFileStatus(path)
	if err != nil || running || pid != 0 {
		t.Fatalf("invalid PID status = (%v, %d, %v), want (false, 0, nil)", running, pid, err)
	}
}
