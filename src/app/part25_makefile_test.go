package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMakefileUsesCanonicalGoCachesAndSourceExclusions(t *testing.T) {
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller could not locate this test")
	}
	makefilePath := filepath.Join(filepath.Dir(source), "..", "..", "Makefile")
	content, err := os.ReadFile(makefilePath)
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	makefile := string(content)
	for _, required := range []string{
		"-e GOMODCACHE=/usr/local/share/go/pkg/mod",
		"-e GOCACHE=/usr/local/share/go/cache",
		"--exclude='.forgejo'",
		"bash scripts/check-generated.sh",
	} {
		if !strings.Contains(makefile, required) {
			t.Errorf("Makefile is missing required setting %q", required)
		}
	}
	for _, forbidden := range []string{
		"go mod tidy;",
		"go mod download;",
		"go run ./src/apigen",
		"go generate ./src/swagger/...",
	} {
		if strings.Contains(makefile, forbidden) {
			t.Errorf("ordinary Make targets still run tracked-source mutation command %q", forbidden)
		}
	}
}
