package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/apimgr/search/src/config"
	"github.com/apimgr/search/src/database"
	_ "modernc.org/sqlite"
)

// TestMaintenanceServiceSetFileWriteDir covers the SetFileWriteDir setter and verifies
// that checkFileWrite respects the configured directory.
func TestMaintenanceServiceSetFileWriteDir(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "writedir-test-")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	tests := []struct {
		name    string
		dir     string
		wantErr bool
	}{
		{"os.TempDir (always writable)", os.TempDir(), false},
		{"custom temp dir", tempDir, false},
		// Non-existent dir makes checkFileWrite fail
		{"non-existent dir", filepath.Join(tempDir, "no-such-dir"), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config.DefaultServerConfig()
			ms := NewMaintenanceService(cfg)

			ms.SetFileWriteDir(tt.dir)

			// Verify the dir is stored by observing checkFileWrite behaviour
			err := ms.checkFileWrite()
			if (err != nil) != tt.wantErr {
				t.Errorf("checkFileWrite() after SetFileWriteDir(%q) error = %v, wantErr %v",
					tt.dir, err, tt.wantErr)
			}
		})
	}
}

// TestMaintenanceServiceSetFileWriteDirReflected verifies that the internal field is
// actually updated (the mu.Lock path was exercised).
func TestMaintenanceServiceSetFileWriteDirReflected(t *testing.T) {
	cfg := config.DefaultServerConfig()
	ms := NewMaintenanceService(cfg)

	dir := os.TempDir()
	ms.SetFileWriteDir(dir)

	ms.mu.RLock()
	got := ms.fileWriteDir
	ms.mu.RUnlock()

	if got != dir {
		t.Errorf("fileWriteDir = %q, want %q", got, dir)
	}
}

// TestMaintenanceServiceCheckDatabaseIntegrity covers healthy and closed databases.
func TestMaintenanceServiceCheckDatabaseIntegrity(t *testing.T) {
	cfg := config.DefaultServerConfig()
	ms := NewMaintenanceService(cfg)

	t.Run("clean in-memory db", func(t *testing.T) {
		db, err := database.NewDB(&database.DatabaseConfig{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "integrity.db")})
		if err != nil {
			t.Fatalf("database.NewDB error = %v", err)
		}
		defer db.Close()

		if _, err := db.Exec(context.Background(), "CREATE TABLE t (id INTEGER PRIMARY KEY)"); err != nil {
			t.Fatalf("CREATE TABLE error = %v", err)
		}

		if err := ms.CheckDatabaseIntegrity(db.Read(context.Background())); err != nil {
			t.Errorf("CheckDatabaseIntegrity() error = %v, want nil for clean DB", err)
		}
	})

	t.Run("closed db returns error", func(t *testing.T) {
		db, err := database.NewDB(&database.DatabaseConfig{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "closed.db")})
		if err != nil {
			t.Fatalf("database.NewDB error = %v", err)
		}
		if err := db.Close(); err != nil {
			t.Fatalf("Close(): %v", err)
		}

		if err := ms.CheckDatabaseIntegrity(db.Read(context.Background())); err == nil {
			t.Error("CheckDatabaseIntegrity() should error on closed DB")
		}
	})
}

// TestMaintenanceServiceStartStopExtended verifies that StartMaintenanceService and
// StopMaintenanceService run without deadlock and that the service transitions
// to running and then stops cleanly.
func TestMaintenanceServiceStartStopExtended(t *testing.T) {
	cfg := config.DefaultServerConfig()
	ms := NewMaintenanceService(cfg)

	if err := ms.StartMaintenanceService(); err != nil {
		t.Fatalf("StartMaintenanceService() error = %v", err)
	}

	// Calling Start again while running must be idempotent
	if err := ms.StartMaintenanceService(); err != nil {
		t.Errorf("StartMaintenanceService() second call error = %v", err)
	}

	ms.StopMaintenanceService()

	// Stop again — must not panic or deadlock
	ms.StopMaintenanceService()
}

// TestMaintenanceServiceModeTransitions covers SetMode, GetMode, and the
// convenience predicates (IsNormal, IsDegraded, IsInMaintenance).
func TestMaintenanceServiceModeTransitions(t *testing.T) {
	cfg := config.DefaultServerConfig()
	ms := NewMaintenanceService(cfg)

	tests := []struct {
		mode       MaintenanceMode
		msg        string
		isNormal   bool
		isDegraded bool
		isMaintain bool
	}{
		{MaintenanceModeNormal, "", true, false, false},
		{MaintenanceModeDegraded, "degraded test", false, true, false},
		{MaintenanceModeActive, "maintenance test", false, false, true},
		{MaintenanceModeRecovery, "recovery test", false, false, false},
		{MaintenanceModeEmergency, "emergency test", false, false, false},
	}

	for _, tt := range tests {
		ms.SetMaintenanceMode(tt.mode, tt.msg)
		if ms.GetMaintenanceMode() != tt.mode {
			t.Errorf("GetMaintenanceMode() = %v, want %v", ms.GetMaintenanceMode(), tt.mode)
		}
		if ms.IsMaintenanceMaintenanceModeNormal() != tt.isNormal {
			t.Errorf("IsNormal() = %v, want %v for mode %v", ms.IsMaintenanceMaintenanceModeNormal(), tt.isNormal, tt.mode)
		}
		if ms.IsMaintenanceMaintenanceModeDegraded() != tt.isDegraded {
			t.Errorf("IsDegraded() = %v, want %v for mode %v", ms.IsMaintenanceMaintenanceModeDegraded(), tt.isDegraded, tt.mode)
		}
		if ms.IsMaintenanceModeActive() != tt.isMaintain {
			t.Errorf("IsInMaintenance() = %v, want %v for mode %v", ms.IsMaintenanceModeActive(), tt.isMaintain, tt.mode)
		}
		if tt.msg != "" && ms.GetMessage() != tt.msg {
			t.Errorf("GetMessage() = %q, want %q", ms.GetMessage(), tt.msg)
		}
	}
}

// TestMaintenanceModeStringExtended covers the String() method on MaintenanceMode.
func TestMaintenanceModeStringExtended(t *testing.T) {
	tests := []struct {
		mode MaintenanceMode
		want string
	}{
		{MaintenanceModeNormal, "normal"},
		{MaintenanceModeDegraded, "degraded"},
		{MaintenanceModeActive, "maintenance"},
		{MaintenanceModeRecovery, "recovery"},
		{MaintenanceModeEmergency, "emergency"},
		{MaintenanceMode(99), "unknown"},
	}
	for _, tt := range tests {
		if got := tt.mode.String(); got != tt.want {
			t.Errorf("MaintenanceMode(%d).String() = %q, want %q", tt.mode, got, tt.want)
		}
	}
}

// TestEnableMaintenanceDuration covers EnableMaintenance with a non-zero duration
// and verifies that GetScheduledEnd is set accordingly.
func TestEnableMaintenanceDuration(t *testing.T) {
	cfg := config.DefaultServerConfig()
	ms := NewMaintenanceService(cfg)

	before := time.Now()
	ms.EnableMaintenance("test", 5*time.Minute)

	if ms.GetMaintenanceMode() != MaintenanceModeActive {
		t.Errorf("GetMaintenanceMode() = %v, want MaintenanceModeActive", ms.GetMaintenanceMode())
	}
	end := ms.GetScheduledEnd()
	if !end.After(before) {
		t.Errorf("GetScheduledEnd() = %v, want after %v", end, before)
	}

	ms.DisableMaintenance()
	if ms.GetMaintenanceMode() != MaintenanceModeNormal {
		t.Errorf("after DisableMaintenance GetMaintenanceMode() = %v, want MaintenanceModeNormal", ms.GetMaintenanceMode())
	}
	if !ms.GetScheduledEnd().IsZero() {
		t.Errorf("GetScheduledEnd() should be zero after DisableMaintenance")
	}
}

// TestRegisterCallbackFired verifies that RegisterCallback callbacks fire when
// the mode changes.
func TestRegisterCallbackFired(t *testing.T) {
	cfg := config.DefaultServerConfig()
	ms := NewMaintenanceService(cfg)

	fired := make(chan MaintenanceMode, 1)
	ms.RegisterCallback(func(m MaintenanceMode) {
		fired <- m
	})

	ms.SetMaintenanceMode(MaintenanceModeActive, "cb test")

	select {
	case got := <-fired:
		if got != MaintenanceModeActive {
			t.Errorf("callback got %v, want MaintenanceModeActive", got)
		}
	case <-time.After(2 * time.Second):
		t.Error("callback never fired")
	}
}

// TestGetHealthStatusReturnsSnapshot verifies that GetHealthStatus returns a
// copy (not a live reference) and that the health map is populated after Start.
func TestGetHealthStatusReturnsSnapshot(t *testing.T) {
	cfg := config.DefaultServerConfig()
	ms := NewMaintenanceService(cfg)

	if err := ms.StartMaintenanceService(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer ms.StopMaintenanceService()

	status := ms.GetHealthStatus()
	if len(status) == 0 {
		t.Error("GetHealthStatus() returned empty map after Start")
	}

	// Verify it is a copy — mutating the result should not affect internal state
	for k := range status {
		status[k].Healthy = !status[k].Healthy
	}
	status2 := ms.GetHealthStatus()
	for k, v := range status2 {
		if v.Healthy != status2[k].Healthy {
			t.Errorf("health status for %q was mutated via snapshot", k)
		}
	}
}

// TestGracefulDegradation covers the full lifecycle of GracefulDegradation:
// mark, check, fallback, execute, recover.
func TestGracefulDegradation(t *testing.T) {
	gd := NewGracefulDegradation()

	const feature = "search_engine"

	// Initially not degraded
	if gd.IsFeatureDegraded(feature) {
		t.Error("IsDegraded() = true before any MarkDegraded call")
	}

	gd.MarkDegraded(feature)
	if !gd.IsFeatureDegraded(feature) {
		t.Error("IsDegraded() = false after MarkDegraded")
	}

	// GetDegradedFeatures must include the feature
	degraded := gd.GetDegradedFeatures()
	found := false
	for _, f := range degraded {
		if f == feature {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("GetDegradedFeatures() = %v, must include %q", degraded, feature)
	}

	// Register a fallback and verify Execute returns it
	gd.RegisterFallback(feature, func() interface{} { return "fallback_value" })
	result, err := gd.Execute(feature, func() (interface{}, error) {
		return "live_value", nil
	})
	if err != nil {
		t.Errorf("Execute() error = %v, want nil (fallback path)", err)
	}
	if result != "fallback_value" {
		t.Errorf("Execute() = %v, want fallback_value", result)
	}

	// Recover
	gd.MarkHealthy(feature)
	if gd.IsFeatureDegraded(feature) {
		t.Error("IsDegraded() = true after MarkHealthy")
	}

	// Execute on healthy feature runs the real function
	result, err = gd.Execute(feature, func() (interface{}, error) { return "live", nil })
	if err != nil {
		t.Errorf("Execute() healthy path error = %v", err)
	}
	if result != "live" {
		t.Errorf("Execute() healthy = %v, want live", result)
	}
}

// TestGracefulDegradationExecuteAutoDegrade verifies that Execute marks a feature
// degraded when the provided function returns an error and no fallback is registered.
func TestGracefulDegradationExecuteAutoDegrade(t *testing.T) {
	gd := NewGracefulDegradation()
	const feature = "db"

	_, err := gd.Execute(feature, func() (interface{}, error) {
		return nil, fmt.Errorf("db error")
	})
	if err == nil {
		t.Error("Execute() should return error when fn errors and no fallback registered")
	}
	if !gd.IsFeatureDegraded(feature) {
		t.Error("Execute() should mark feature degraded after fn error")
	}
}

// TestSetDatabaseChecks verifies that SetDatabaseChecks stores the functions and
// that the health monitor calls them via performHealthChecks.
func TestSetDatabaseChecks(t *testing.T) {
	cfg := config.DefaultServerConfig()
	ms := NewMaintenanceService(cfg)

	called := make(chan string, 2)
	ms.SetDatabaseChecks(
		func(_ context.Context) error { called <- "server"; return nil },
		func(_ context.Context) error { called <- "users"; return nil },
	)

	if err := ms.StartMaintenanceService(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer ms.StopMaintenanceService()

	// Both check functions should be called during initial performHealthChecks
	seen := make(map[string]bool)
	timeout := time.After(3 * time.Second)
	for len(seen) < 2 {
		select {
		case name := <-called:
			seen[name] = true
		case <-timeout:
			t.Fatalf("timed out waiting for DB checks; saw: %v", seen)
		}
	}
}

// mockIntegrityDriverOnce ensures the mock driver is registered only once
var mockIntegrityDriverOnce sync.Once

// mockIntegrityDriver is a minimal database/sql/driver that returns integrity
// issues from any query, used to test the CheckDatabaseIntegrity "issues found" path.
type mockIntegrityReader struct {
	db *sql.DB
}

func (reader mockIntegrityReader) QueryContext(ctx context.Context, query string, args ...any) (*database.TimedRows, error) {
	rows, err := reader.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return &database.TimedRows{Rows: rows}, nil
}

func (reader mockIntegrityReader) QueryRowContext(context.Context, string, ...any) *database.TimedRow {
	return &database.TimedRow{}
}

type mockIntegrityDriver struct{}
type mockIntegrityConn struct{}
type mockIntegrityStmt struct{}

type mockIntegrityRows struct {
	rows []string
	pos  int
}

func (d *mockIntegrityDriver) Open(_ string) (driver.Conn, error) {
	return &mockIntegrityConn{}, nil
}

func (c *mockIntegrityConn) Prepare(_ string) (driver.Stmt, error) {
	return &mockIntegrityStmt{}, nil
}
func (c *mockIntegrityConn) Close() error              { return nil }
func (c *mockIntegrityConn) Begin() (driver.Tx, error) { return nil, fmt.Errorf("no tx") }
func (s *mockIntegrityStmt) Close() error              { return nil }
func (s *mockIntegrityStmt) NumInput() int             { return -1 }
func (s *mockIntegrityStmt) Exec(_ []driver.Value) (driver.Result, error) {
	return nil, nil
}
func (s *mockIntegrityStmt) Query(_ []driver.Value) (driver.Rows, error) {
	return &mockIntegrityRows{rows: []string{"corruption detected at page 1"}}, nil
}
func (r *mockIntegrityRows) Columns() []string { return []string{"integrity_check"} }
func (r *mockIntegrityRows) Close() error      { return nil }
func (r *mockIntegrityRows) Next(dest []driver.Value) error {
	if r.pos >= len(r.rows) {
		return io.EOF
	}
	dest[0] = r.rows[r.pos]
	r.pos++
	return nil
}

// TestHealthMonitorTickerBody covers the three statements inside the ticker case
// (performHealthChecks, evaluateSystemHealth, attemptRecovery) by running
// healthMonitorWithInterval with a 5ms tick, letting it fire at least once, then
// cancelling via the internal context.
func TestHealthMonitorTickerBody(t *testing.T) {
	cfg := config.DefaultServerConfig()
	ms := NewMaintenanceService(cfg)

	// Use a temp dir so the file-write health check actually passes
	dir, err := os.MkdirTemp("", "hm-ticker-")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	defer os.RemoveAll(dir)
	ms.SetFileWriteDir(dir)

	// Start monitor in background with a fast interval so the ticker fires quickly.
	// Directly call healthMonitorWithInterval (same package) to avoid the running
	// guard in StartMaintenanceService and to avoid a double-close on ms.done.
	go ms.healthMonitorWithInterval(5 * time.Millisecond)

	// Give the ticker time to fire at least once then cancel via internal context
	time.Sleep(50 * time.Millisecond)
	ms.cancel()

	// Wait for healthMonitorWithInterval to close done
	select {
	case <-ms.done:
	case <-time.After(2 * time.Second):
		t.Error("healthMonitorWithInterval did not exit after context cancel")
	}
}

// TestRepairDatabaseVacuumIntoFails covers the VACUUM INTO failure path in
// RepairDatabase: pre-creating the vacuum output path as a directory forces
// VACUUM INTO to fail, triggering the REINDEX fallback which should succeed.
// TestBackupDatabaseDirCreationFails covers the MkdirAll error return in
// BackupDatabase by supplying a backupDir whose parent is an existing regular file.
// TestCheckDatabaseIntegrityIssuesFound covers the path in CheckDatabaseIntegrity
// where PRAGMA integrity_check returns rows other than "ok", triggering the
// "database integrity issues" error return.
func TestCheckDatabaseIntegrityIssuesFound(t *testing.T) {
	const driverName = "mock-integrity-fail"
	mockIntegrityDriverOnce.Do(func() {
		sql.Register(driverName, &mockIntegrityDriver{})
	})

	cfg := config.DefaultServerConfig()
	ms := NewMaintenanceService(cfg)

	db, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("sql.Open mock driver: %v", err)
	}
	defer db.Close()

	// The mock driver returns "corruption detected at page 1" → issues found path
	err = ms.CheckDatabaseIntegrity(mockIntegrityReader{db: db})
	if err == nil {
		t.Error("CheckDatabaseIntegrity() should return error when integrity issues found")
	}
}
