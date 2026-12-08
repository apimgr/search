package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTestingScriptsFollowPart28HostAndIncusRules(t *testing.T) {
	_, sourceFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller did not return the test source path")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(sourceFile), "../.."))

	runTests, err := os.ReadFile(filepath.Join(root, "tests/run_tests.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(runTests), "exit 69") {
		t.Error("tests/run_tests.sh must use EX_UNAVAILABLE when Docker is missing")
	}

	e2e, err := os.ReadFile(filepath.Join(root, "tests/e2e.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(e2e), "exit 69") {
		t.Error("tests/e2e.sh must use EX_UNAVAILABLE when Docker is missing")
	}
	if !strings.Contains(string(e2e), "E2E_ARTIFACT_DIR=/out/failures") {
		t.Error("tests/e2e.sh must put browser failure artifacts under the isolated run directory")
	}

	serverProcess, err := os.ReadFile(filepath.Join(root, "tests/e2e/server_process_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	serverHarness, err := os.ReadFile(filepath.Join(root, "tests/e2e/harness_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	serverProcessContract := string(serverProcess) + string(serverHarness)
	for _, requirement := range []string{"64000 +", "Process.Pid", "syscall.SIGTERM", "Process.Kill", "TestE2EServerUsesOneCapturedPIDAndReservedPort"} {
		if !strings.Contains(serverProcessContract, requirement) {
			t.Errorf("E2E server process lifecycle is missing %q", requirement)
		}
	}

	routeInventory, err := os.ReadFile(filepath.Join(root, "tests/e2e/api_route_inventory_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, requirement := range []string{"CanonicalRouteDefinitions()", "CanonicalServerRouteDefinitions()", "TestRunningServerExercisesCanonicalAPIRouteInventory"} {
		if !strings.Contains(string(routeInventory), requirement) {
			t.Errorf("E2E API route inventory is missing %q", requirement)
		}
	}

	browserHarness, err := os.ReadFile(filepath.Join(root, "tests/e2e/browser_harness_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, artifact := range []string{"OuterHTML(\"html\"", "CaptureScreenshot", "server.log", "error.log"} {
		if !strings.Contains(string(browserHarness), artifact) {
			t.Errorf("browser failure harness is missing artifact capture %q", artifact)
		}
	}

	incus, err := os.ReadFile(filepath.Join(root, "tests/incus.sh"))
	if err != nil {
		t.Fatal(err)
	}
	incusScript := string(incus)
	if !strings.Contains(incusScript, `INCUS_IMAGE_OPENRC="images:alpine/3.25"`) {
		t.Error("tests/incus.sh must use the current pinned Alpine stable image")
	}
	for _, forbidden := range []string{"incus network create", "--network \"$INCUS_NETWORK\""} {
		if strings.Contains(incusScript, forbidden) {
			t.Errorf("tests/incus.sh must use shared Incus networking, found %q", forbidden)
		}
	}

	for _, name := range []string{"tests/docker.sh", "tests/incus.sh"} {
		script, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(script), "Public API Rate Limit Test") || !strings.Contains(string(script), "= 429") {
			t.Errorf("%s must assert that a public route returns HTTP 429 after a burst", name)
		}
		if !strings.Contains(string(script), "server/swagger") || !strings.Contains(string(script), "api-routes.tsv") {
			t.Errorf("%s must exercise the API methods and paths from the running server's OpenAPI route inventory", name)
		}
	}
}
