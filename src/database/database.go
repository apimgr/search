package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/apimgr/search/src/common/timing"
	"github.com/google/uuid"

	// Database drivers per AI.md PART 5: only SQLite and libSQL allowed
	// libSQL/Turso
	_ "github.com/tursodatabase/libsql-client-go/libsql"
	// SQLite
	_ "modernc.org/sqlite"
)

// normalizeDriver maps user-friendly config values to actual Go driver names.
// Per AI.md PART 5: only modernc.org/sqlite and libsql-client-go are allowed
func normalizeDriver(driver string) string {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "sqlite", "sqlite2", "sqlite3":
		return "sqlite"
	case "libsql", "turso":
		return "libsql"
	default:
		return driver
	}
}

// DB represents a single database connection
type DB struct {
	// db and readDB are private store handles; integrations receive only Reader.
	db                 *sql.DB
	readDB             *sql.DB
	remoteDB           *sql.DB
	mirror             *localMirror
	driver             string
	dsn                string
	mu                 sync.RWMutex
	failoverMu         sync.Mutex
	writeMu            sync.Mutex
	ready              bool
	degraded           bool
	mirrorSyncing      bool
	busyObserver       func(time.Duration, string)
	queryObserver      QueryObserver
	diagnosticObserver QueryDiagnosticObserver
	mirrorEventHandler func(string, error, int, int)
}

// QueryObserver records a bounded SQL operation/table classification without
// exposing query text or argument values to metrics or logs.
type QueryObserver func(operation, table string, duration time.Duration, err error)

// QueryDiagnosticObserver receives sanitized query text, elapsed time,
// affected or returned rows, and a query error for debug-only diagnostics.
type QueryDiagnosticObserver func(query string, operation, table string, duration time.Duration, rows int64, err error)

var (
	diagnosticSQLString       = regexp.MustCompile(`'(?:''|[^'])*'`)
	diagnosticSQLNumber       = regexp.MustCompile(`\b[0-9]+(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?\b`)
	diagnosticSQLBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	diagnosticSQLLineComment  = regexp.MustCompile(`--[^\r\n]*`)
)

func sanitizeDiagnosticQuery(query string) string {
	query = diagnosticSQLString.ReplaceAllString(query, "'[redacted]'")
	query = diagnosticSQLBlockComment.ReplaceAllString(query, "[comment]")
	query = diagnosticSQLLineComment.ReplaceAllString(query, "[comment]")
	query = diagnosticSQLNumber.ReplaceAllString(query, "?")
	query = strings.Join(strings.Fields(query), " ")
	if len(query) > 4096 {
		query = query[:4096] + "[truncated]"
	}
	return query
}

// Tx is the instrumented SQL transaction surface used by DB.Write callbacks.
type Tx interface {
	Exec(query string, args ...any) (sql.Result, error)
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*TimedRows, error)
	QueryRow(query string, args ...any) *TimedRow
	QueryRowContext(context.Context, string, ...any) *TimedRow
}

type observedTx struct {
	tx       *sql.Tx
	ctx      context.Context
	observe  func(string, time.Duration, error)
	diagnose func(string, time.Duration, int64, error)
}

type capturedStatement struct {
	query string
	args  []any
}

type capturingTx struct {
	observed   observedTx
	raw        *sql.Tx
	mirror     *localMirror
	ctx        context.Context
	journal    bool
	before     map[string]map[string]mirrorRow
	statements []capturedStatement
	changed    map[string]struct{}
}

func (tx *capturingTx) changedTables() map[string]struct{} { return tx.changed }

func (tx *capturingTx) Exec(query string, args ...any) (sql.Result, error) {
	return tx.ExecContext(tx.ctx, query, args...)
}

func (tx *capturingTx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	operation, table := QueryMetricLabels(query)
	if operation != "" && !isMirrorExcludedTable(table) {
		tx.changed[table] = struct{}{}
	}
	if tx.journal && operation != "" && !isMirrorExcludedTable(table) {
		if _, exists := tx.before[table]; !exists {
			before, err := tx.mirror.snapshotTable(ctx, tx.raw, table)
			if err != nil {
				return nil, err
			}
			tx.before[table] = before
		}
	}
	result, err := tx.observed.ExecContext(ctx, query, args...)
	if err == nil {
		tx.statements = append(tx.statements, capturedStatement{query: query, args: cloneSQLArgs(args)})
	}
	return result, err
}

func (tx *capturingTx) QueryContext(ctx context.Context, query string, args ...any) (*TimedRows, error) {
	return tx.observed.QueryContext(ctx, query, args...)
}

func (tx *capturingTx) QueryRow(query string, args ...any) *TimedRow {
	return tx.observed.QueryRow(query, args...)
}

func (tx *capturingTx) QueryRowContext(ctx context.Context, query string, args ...any) *TimedRow {
	return tx.observed.QueryRowContext(ctx, query, args...)
}

func cloneSQLArgs(args []any) []any {
	cloned := append([]any(nil), args...)
	for index, value := range cloned {
		if bytes, ok := value.([]byte); ok {
			cloned[index] = append([]byte(nil), bytes...)
		}
	}
	return cloned
}

func (tx observedTx) Exec(query string, args ...any) (sql.Result, error) {
	ctx := tx.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return tx.ExecContext(ctx, query, args...)
}

func (tx observedTx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	started := time.Now()
	result, err := tx.tx.ExecContext(ctx, query, args...)
	duration := time.Since(started)
	timing.AddDatabase(ctx, duration)
	tx.observe(query, duration, err)
	if tx.diagnose != nil {
		tx.diagnose(query, duration, affectedRows(result, err), err)
	}
	return result, err
}

func (tx observedTx) QueryContext(ctx context.Context, query string, args ...any) (*TimedRows, error) {
	started := time.Now()
	rows, err := tx.tx.QueryContext(ctx, query, args...)
	duration := time.Since(started)
	if err != nil {
		timing.AddDatabase(ctx, duration)
	}
	tx.observe(query, duration, err)
	if err != nil {
		if tx.diagnose != nil {
			tx.diagnose(query, duration, 0, err)
		}
		return nil, err
	}
	wrapped := &TimedRows{Rows: rows}
	wrapped.onDone = func(_ int64, _ error) { timing.AddDatabase(ctx, time.Since(started)) }
	if tx.diagnose != nil {
		previousOnDone := wrapped.onDone
		wrapped.onDone = func(count int64, rowErr error) {
			previousOnDone(count, rowErr)
			tx.diagnose(query, time.Since(started), count, rowErr)
		}
	}
	return wrapped, nil
}

func (tx observedTx) QueryRow(query string, args ...any) *TimedRow {
	ctx := tx.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return tx.QueryRowContext(ctx, query, args...)
}

func (tx observedTx) QueryRowContext(ctx context.Context, query string, args ...any) *TimedRow {
	started := time.Now()
	row := tx.tx.QueryRowContext(ctx, query, args...)
	wrapped := &TimedRow{row: row, started: started}
	wrapped.observe = func(duration time.Duration, err error) {
		timing.AddDatabase(ctx, duration)
		tx.observe(query, duration, err)
	}
	if tx.diagnose != nil {
		wrapped.diagnose = func(count int64, err error) { tx.diagnose(query, time.Since(started), count, err) }
	}
	return wrapped
}

// Reader is the read-only database surface exposed to integrations. It keeps
// the underlying pooled handle private and cannot execute writes.
type Reader interface {
	QueryContext(context.Context, string, ...any) (*TimedRows, error)
	QueryRowContext(context.Context, string, ...any) *TimedRow
}

type readStore struct {
	db                 *sql.DB
	owner              *DB
	queryObserver      QueryObserver
	diagnosticObserver QueryDiagnosticObserver
}

func (store readStore) QueryContext(ctx context.Context, query string, args ...any) (*TimedRows, error) {
	started := time.Now()
	handle := store.db
	if store.owner != nil {
		handle = store.owner.selectReadDB(ctx, query)
	}
	rows, err := handle.QueryContext(ctx, query, args...)
	if err != nil && store.owner != nil && store.owner.activateMirror(err) {
		handle = store.owner.mirror.db
		rows, err = handle.QueryContext(ctx, query, args...)
	}
	if store.queryObserver != nil {
		operation, table := QueryMetricLabels(query)
		if operation != "" {
			store.queryObserver(operation, table, time.Since(started), err)
		}
	}
	if err != nil {
		timing.AddDatabase(ctx, time.Since(started))
		if store.diagnosticObserver != nil {
			operation, table := QueryMetricLabels(query)
			store.diagnosticObserver(sanitizeDiagnosticQuery(query), operation, table, time.Since(started), 0, err)
		}
		return nil, err
	}
	wrapped := &TimedRows{Rows: rows}
	wrapped.onDone = func(_ int64, _ error) { timing.AddDatabase(ctx, time.Since(started)) }
	if store.diagnosticObserver != nil {
		operation, table := QueryMetricLabels(query)
		previousOnDone := wrapped.onDone
		wrapped.onDone = func(count int64, rowErr error) {
			previousOnDone(count, rowErr)
			store.diagnosticObserver(sanitizeDiagnosticQuery(query), operation, table, time.Since(started), count, rowErr)
		}
	}
	return wrapped, nil
}

func (store readStore) QueryRowContext(ctx context.Context, query string, args ...any) *TimedRow {
	started := time.Now()
	handle := store.db
	if store.owner != nil {
		handle = store.owner.selectReadDB(ctx, query)
	}
	row := handle.QueryRowContext(ctx, query, args...)
	wrapped := &TimedRow{row: row, started: started}
	if store.owner != nil && handle == store.owner.remoteDB {
		wrapped.fallback = func(original error, destinations ...any) error {
			if !store.owner.activateMirror(original) {
				return original
			}
			return store.owner.mirror.db.QueryRowContext(ctx, query, args...).Scan(destinations...)
		}
	}
	wrapped.observe = func(duration time.Duration, err error) {
		timing.AddDatabase(ctx, duration)
		if store.queryObserver != nil {
			operation, table := QueryMetricLabels(query)
			if operation != "" {
				store.queryObserver(operation, table, duration, err)
			}
		}
	}
	if store.diagnosticObserver != nil {
		operation, table := QueryMetricLabels(query)
		wrapped.diagnose = func(count int64, err error) {
			store.diagnosticObserver(sanitizeDiagnosticQuery(query), operation, table, time.Since(started), count, err)
		}
	}
	return wrapped
}

func (db *DB) selectReadDB(ctx context.Context, query string) *sql.DB {
	db.mu.RLock()
	defer db.mu.RUnlock()
	return db.selectReadDBLocked(ctx, query)
}

func (db *DB) selectReadDBLocked(ctx context.Context, query string) *sql.DB {
	if db.degraded {
		return db.db
	}
	if db.driver == "sqlite" && db.readDB != nil {
		return db.readDB
	}
	_, table := QueryMetricLabels(query)
	if db.mirror != nil && table != "" && db.mirror.isFresh(ctx, table) {
		return db.mirror.db
	}
	if db.readDB != nil {
		return db.readDB
	}
	return db.db
}

func (db *DB) activateMirror(err error) bool {
	if db == nil || db.driver != "libsql" || !isRemoteConnectionError(err) {
		return false
	}
	db.mu.Lock()
	if db.degraded {
		db.mu.Unlock()
		return true
	}
	if db.mirror == nil {
		db.mu.Unlock()
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	if !db.mirror.hasCompletedSync(ctx) {
		cancel()
		db.mu.Unlock()
		return false
	}
	cancel()
	handler := db.mirrorEventHandler
	db.db = db.mirror.db
	db.degraded = true
	db.mu.Unlock()
	safeError := sanitizeMirrorError(err)
	slog.Error("Database degraded: the remote database is unreachable (" + safeError + "); running from the local SQLite mirror. Fix the remote database now: writes are kept locally and synced when it returns.")
	if handler != nil {
		go handler("database.degraded", err, 0, 0)
	}
	return true
}

func (db *DB) reportMirrorEvent(event string, err error, replayed, conflicts int) {
	db.mu.RLock()
	handler := db.mirrorEventHandler
	db.mu.RUnlock()
	if handler != nil {
		go handler(event, err, replayed, conflicts)
	}
}

func isRemoteConnectionError(err error) bool {
	if err == nil {
		return false
	}
	for _, target := range []error{syscall.ECONNREFUSED, syscall.ECONNRESET, syscall.EHOSTUNREACH, syscall.ENETUNREACH, syscall.ETIMEDOUT} {
		if errors.Is(err, target) {
			return true
		}
	}
	var networkError net.Error
	if errors.As(err, &networkError) {
		return true
	}
	message := strings.ToLower(err.Error())
	for _, fragment := range []string{"connection refused", "connection reset", "connection closed", "network is unreachable", "no such host", "transport is closing", "dial tcp", "i/o timeout", "unexpected eof"} {
		if strings.Contains(message, fragment) {
			return true
		}
	}
	return false
}

func sanitizeMirrorError(err error) string {
	message := strings.TrimSpace(err.Error())
	if strings.Contains(message, "@") || strings.Contains(message, "authToken=") {
		return "connection failed"
	}
	return message
}

// DatabaseManager manages both server and users databases per AI.md PART 24
// Two separate databases:
// - server.db: Admin credentials, server state, scheduler
// - user.db: User accounts, tokens, sessions
type DatabaseManager struct {
	serverDB           *DB
	usersDB            *DB
	dataDir            string
	config             *DatabaseConfig
	mu                 sync.RWMutex
	syncOnce           sync.Once
	syncCancel         context.CancelFunc
	syncDone           chan struct{}
	mirrorEventHandler func(string, error, int, int)
}

// DatabaseConfig holds database configuration
type DatabaseConfig struct {
	// sqlite or libsql (turso)
	Driver string `yaml:"driver"`
	// connection string (for non-sqlite)
	DSN string `yaml:"dsn"`
	// data directory (for sqlite)
	DataDir string `yaml:"data_dir"`
	// max open connections
	MaxOpen int `yaml:"max_open"`
	// max idle connections
	MaxIdle int `yaml:"max_idle"`
	// connection max lifetime in seconds
	Lifetime int `yaml:"lifetime"`
	// max idle time in seconds before an idle connection is closed
	// (AI.md PART 10 "Connection Pool Configuration": server.database.pool.max_idle_time)
	IdleTime int `yaml:"max_idle_time"`
	// Remote databases always use a local SQLite mirror.
	MirrorPath         string        `yaml:"mirror_path"`
	MirrorSyncInterval time.Duration `yaml:"mirror_sync_interval"`
	MirrorMaxAge       time.Duration `yaml:"mirror_max_age"`
}

// DefaultDatabaseConfig returns default database configuration
func DefaultDatabaseConfig() *DatabaseConfig {
	return &DatabaseConfig{
		Driver:   "sqlite",
		DataDir:  "/data/db/sqlite",
		MaxOpen:  10,
		MaxIdle:  5,
		Lifetime: 300,
		IdleTime: 60,
	}
}

// NewDatabaseManager creates a new database manager with two databases
func NewDatabaseManager(cfg *DatabaseConfig) (*DatabaseManager, error) {
	if cfg == nil {
		cfg = DefaultDatabaseConfig()
	}

	configCopy := *cfg
	dm := &DatabaseManager{dataDir: cfg.DataDir, config: &configCopy}

	// Ensure database directory exists
	if err := os.MkdirAll(cfg.DataDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create database directory: %w", err)
	}

	// Create server database
	serverDB, err := dm.connectDatabase(cfg, "server.db")
	if err != nil {
		return nil, fmt.Errorf("failed to connect server database: %w", err)
	}
	dm.serverDB = serverDB

	// Create users database
	usersDB, err := dm.connectDatabase(cfg, "user.db")
	if err != nil {
		return nil, fmt.Errorf("failed to connect users database: %w", errors.Join(err, serverDB.Close()))
	}
	dm.usersDB = usersDB

	return dm, nil
}

// NewRecoverableDatabaseManager preserves a manager handle after a failed
// initial connection so the server can retry initialization in-process.
func NewRecoverableDatabaseManager(cfg *DatabaseConfig) (*DatabaseManager, error) {
	if cfg == nil {
		cfg = DefaultDatabaseConfig()
	}
	configCopy := *cfg
	dm := &DatabaseManager{dataDir: configCopy.DataDir, config: &configCopy}
	if err := dm.Reconnect(); err != nil {
		return dm, err
	}
	return dm, nil
}

// Reconnect fills any missing database handles using the manager's original
// configuration. Existing live handles are preserved.
func (dm *DatabaseManager) Reconnect() error {
	if dm == nil {
		return errors.New("database manager is nil")
	}
	dm.mu.Lock()
	defer dm.mu.Unlock()
	if dm.config == nil {
		return errors.New("database manager has no recovery configuration")
	}
	if err := os.MkdirAll(dm.config.DataDir, 0755); err != nil {
		return fmt.Errorf("failed to create database directory: %w", err)
	}
	if dm.serverDB == nil {
		serverDB, err := dm.connectDatabase(dm.config, "server.db")
		if err != nil {
			return fmt.Errorf("failed to reconnect server database: %w", err)
		}
		dm.serverDB = serverDB
	}
	if dm.usersDB == nil {
		usersDB, err := dm.connectDatabase(dm.config, "user.db")
		if err != nil {
			return fmt.Errorf("failed to reconnect users database: %w", err)
		}
		dm.usersDB = usersDB
	}
	return nil
}

// connectDatabase creates a connection to a specific database
// Per AI.md PART 5: Multi-database driver support with config aliases
func (dm *DatabaseManager) connectDatabase(cfg *DatabaseConfig, dbName string) (*DB, error) {
	// Normalize driver name per AI.md PART 5
	normalizedDriver := normalizeDriver(cfg.Driver)

	db := &DB{
		driver: normalizedDriver,
	}

	var err error
	switch normalizedDriver {
	case "sqlite":
		// SQLite uses independent read and write pools. The write pool is
		// single-connection and uses BEGIN IMMEDIATE; every read connection is
		// query-only. DSN pragmas apply to every connection in each pool.
		dbPath := filepath.Join(cfg.DataDir, dbName)
		if dbName == "server.db" && cfg.DSN != "" {
			dbPath = cfg.DSN
		}
		db.dsn = dbPath
		db.db, err = sql.Open("sqlite", sqliteDSNWithPragmas(db.dsn)+"&_txlock=immediate")
		if err != nil {
			return nil, fmt.Errorf("failed to open sqlite database: %w", err)
		}
		db.readDB, err = sql.Open("sqlite", sqliteDSNWithPragmas(db.dsn)+"&_pragma=query_only(1)")
		if err != nil {
			_ = db.db.Close()
			return nil, fmt.Errorf("failed to open sqlite read database: %w", err)
		}

	case "libsql":
		// libSQL/Turso - uses DSN from config
		// DSN format: libsql://your-db.turso.io?authToken=xxx
		// Or: https://your-db.turso.io with separate token
		if cfg.DSN == "" {
			return nil, fmt.Errorf("libsql requires DSN in config (libsql://host?authToken=xxx)")
		}
		db.dsn = cfg.DSN
		db.db, err = sql.Open("libsql", db.dsn)
		if err != nil {
			return nil, fmt.Errorf("failed to open libsql database: %w", err)
		}
		db.remoteDB = db.db
		db.mirror, err = openLocalMirror(cfg.MirrorPath, cfg.MaxOpen, cfg.MirrorSyncInterval, cfg.MirrorMaxAge)
		if err != nil {
			_ = db.db.Close()
			return nil, fmt.Errorf("open local SQLite mirror: %w", err)
		}

	default:
		return nil, fmt.Errorf("unsupported database driver: %s (supported: sqlite, libsql)", cfg.Driver)
	}

	// Configure separate write and read pools for SQLite.
	db.applyPoolSettings(cfg)

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.db.PingContext(ctx); err != nil {
		if db.driver == "libsql" && db.mirror.hasCompletedSync(ctx) {
			db.db = db.mirror.db
			db.degraded = true
			db.ready = true
			slog.Error("Database degraded: the remote database is unreachable (" + sanitizeMirrorError(err) + "); running from the local SQLite mirror. Fix the remote database now: writes are kept locally and synced when it returns.")
			return db, nil
		}
		// Close the handle the failed Ping left open; sql.Open succeeds
		// lazily, so returning here without Close leaks the pool.
		closeErr := db.db.Close()
		db.db = nil
		mirrorErr := db.mirror.close()
		db.mirror = nil
		return nil, fmt.Errorf("failed to ping database: %w", errors.Join(err, closeErr, mirrorErr))
	}
	if db.readDB != nil {
		if err := verifySQLiteSetup(ctx, db.db, db.readDB, db.dsn); err != nil {
			_ = db.readDB.Close()
			_ = db.db.Close()
			return nil, err
		}
	}

	db.ready = true
	return db, nil
}

// applyPoolSettings keeps SQLite writes on one connection and uses a pooled
// read handle. Remote libSQL uses a single configured pool.
func (db *DB) applyPoolSettings(cfg *DatabaseConfig) {
	maxOpen := max(cfg.MaxOpen, 1)
	idleTime := cfg.IdleTime
	if idleTime <= 0 {
		idleTime = 60
	}
	if db.driver == "sqlite" && db.readDB != nil {
		db.db.SetMaxOpenConns(1)
		db.db.SetMaxIdleConns(1)
		db.db.SetConnMaxLifetime(0)
		db.db.SetConnMaxIdleTime(0)
		db.readDB.SetMaxOpenConns(maxOpen)
		db.readDB.SetMaxIdleConns(min(maxOpen, max(cfg.MaxIdle, 1)))
		db.readDB.SetConnMaxLifetime(time.Duration(cfg.Lifetime) * time.Second)
		db.readDB.SetConnMaxIdleTime(time.Duration(idleTime) * time.Second)
		return
	}
	db.db.SetMaxOpenConns(maxOpen)
	db.db.SetMaxIdleConns(min(maxOpen, max(cfg.MaxIdle, 1)))
	db.db.SetConnMaxLifetime(time.Duration(cfg.Lifetime) * time.Second)
	db.db.SetConnMaxIdleTime(time.Duration(idleTime) * time.Second)
}

// sqliteDSNWithPragmas appends modernc.org/sqlite's shorthand _pragma query
// parameters to a plain file path DSN so every pooled connection (not just
// the one used for the startup Ping) gets foreign_keys/WAL/busy_timeout.
// An empty path is left untouched: modernc.org/sqlite only strips the query
// string from the DSN when '?' is not the first character, so appending the
// pragma suffix to an empty path would make the literal string
// "?_pragma=..." get opened as a filename instead of being parsed as query
// parameters.
func sqliteDSNWithPragmas(path string) string {
	if path == "" {
		return path
	}
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	return path + separator + "_pragma=foreign_keys(ON)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(10000)"
}

func verifySQLiteSetup(ctx context.Context, writeDB, readDB *sql.DB, path string) error {
	if err := readDB.PingContext(ctx); err != nil {
		return fmt.Errorf("failed to ping read database: %w", err)
	}
	var journalMode string
	if err := writeDB.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil {
		return fmt.Errorf("failed to verify sqlite journal mode for %s: %w", path, err)
	}
	if strings.Contains(path, "mode=memory") {
		return nil
	}
	if !strings.EqualFold(journalMode, "wal") {
		return fmt.Errorf("sqlite database %s requires WAL journal mode (got %q)", path, journalMode)
	}
	return nil
}

// ServerDB returns the server database connection
func (dm *DatabaseManager) ServerDB() *DB {
	dm.mu.RLock()
	defer dm.mu.RUnlock()
	return dm.serverDB
}

// UsersDB returns the users database connection
func (dm *DatabaseManager) UsersDB() *DB {
	dm.mu.RLock()
	defer dm.mu.RUnlock()
	return dm.usersDB
}

// Close closes both database connections
func (dm *DatabaseManager) Close() error {
	if dm.syncCancel != nil {
		dm.syncCancel()
		if dm.syncDone != nil {
			<-dm.syncDone
		}
	}
	dm.mu.Lock()
	defer dm.mu.Unlock()

	var errs []error
	if dm.serverDB != nil {
		if err := dm.serverDB.Close(); err != nil {
			errs = append(errs, fmt.Errorf("server db: %w", err))
		}
	}
	if dm.usersDB != nil {
		if err := dm.usersDB.Close(); err != nil {
			errs = append(errs, fmt.Errorf("users db: %w", err))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("errors closing databases: %v", errs)
	}
	return nil
}

// StartMirrorSync starts the remote mirror refresh and recovery loop.
func (dm *DatabaseManager) StartMirrorSync(ctx context.Context) {
	if dm == nil || dm.ServerDB() == nil || dm.ServerDB().mirror == nil {
		return
	}
	dm.syncOnce.Do(func() {
		if ctx == nil {
			ctx = context.Background()
		}
		loopContext, cancel := context.WithCancel(ctx)
		dm.syncCancel = cancel
		dm.syncDone = make(chan struct{})
		go func() {
			defer close(dm.syncDone)
			interval := dm.ServerDB().mirror.interval
			if interval <= 0 {
				interval = 30 * time.Second
			}
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			lastDegradedWarning := time.Time{}
			if dm.ServerDB().IsDegraded() {
				lastDegradedWarning = time.Now()
			}
			for {
				select {
				case <-loopContext.Done():
					return
				case <-ticker.C:
					database := dm.ServerDB()
					if err := database.syncMirror(loopContext); err != nil && !errors.Is(err, context.Canceled) {
						if database.IsDegraded() {
							if lastDegradedWarning.IsZero() {
								lastDegradedWarning = time.Now()
							} else if time.Since(lastDegradedWarning) >= 15*time.Minute {
								message := "Database degraded: the remote database is unreachable (" + sanitizeMirrorError(err) + "); running from the local SQLite mirror. Fix the remote database now: writes are kept locally and synced when it returns."
								slog.Error(message)
								lastDegradedWarning = time.Now()
							}
						} else {
							slog.Warn("remote SQLite mirror synchronization failed", "err", sanitizeMirrorError(err))
						}
					} else if !database.IsDegraded() {
						lastDegradedWarning = time.Time{}
					}
				}
			}
		}()
	})
}

// IsReady returns true if both databases are ready
func (dm *DatabaseManager) IsReady() bool {
	dm.mu.RLock()
	defer dm.mu.RUnlock()
	return dm.serverDB != nil && dm.serverDB.IsReady() &&
		dm.usersDB != nil && dm.usersDB.IsReady()
}

// Ping checks connectivity to both databases
func (dm *DatabaseManager) Ping(ctx context.Context) error {
	if err := dm.serverDB.Ping(ctx); err != nil {
		return fmt.Errorf("server db: %w", err)
	}
	if err := dm.usersDB.Ping(ctx); err != nil {
		return fmt.Errorf("users db: %w", err)
	}
	return nil
}

// Probe executes the same trivial read against each database's write and read
// handles, so the health endpoint and scheduled database notification task
// observe SQLite read-pool failures as well as connection failures.
func (dm *DatabaseManager) Probe(ctx context.Context) error {
	for _, item := range []struct {
		name string
		db   *DB
	}{{name: "server", db: dm.ServerDB()}, {name: "users", db: dm.UsersDB()}} {
		if item.db == nil {
			return fmt.Errorf("%s db is unavailable", item.name)
		}
		if err := item.db.Probe(ctx); err != nil {
			return fmt.Errorf("%s db: %w", item.name, err)
		}
	}
	return nil
}

// SetBusyObserver installs an optional observer for delayed SQLite writes.
func (dm *DatabaseManager) SetBusyObserver(observer func(time.Duration, string)) {
	dm.mu.Lock()
	defer dm.mu.Unlock()
	if dm.serverDB != nil {
		dm.serverDB.SetBusyObserver(observer)
	}
	if dm.usersDB != nil {
		dm.usersDB.SetBusyObserver(observer)
	}
}

// SetMirrorEventHandler installs callbacks for remote mirror transitions.
func (dm *DatabaseManager) SetMirrorEventHandler(handler func(string, error, int, int)) {
	if dm == nil {
		return
	}
	dm.mu.Lock()
	dm.mirrorEventHandler = handler
	serverDB := dm.serverDB
	usersDB := dm.usersDB
	dm.mu.Unlock()
	for _, db := range []*DB{serverDB, usersDB} {
		if db == nil {
			continue
		}
		db.mu.Lock()
		db.mirrorEventHandler = handler
		degraded := db.degraded
		db.mu.Unlock()
		if degraded && db == serverDB && handler != nil {
			handler("database.degraded", errors.New("remote database unavailable at startup"), 0, 0)
		}
	}
}

// SetQueryObserver installs one observer on both managed databases.
func (dm *DatabaseManager) SetQueryObserver(observer QueryObserver) {
	dm.mu.Lock()
	defer dm.mu.Unlock()
	if dm.serverDB != nil {
		dm.serverDB.SetQueryObserver(observer)
	}
	if dm.usersDB != nil {
		dm.usersDB.SetQueryObserver(observer)
	}
}

// SetQueryDiagnosticObserver installs a debug-only query observer on both
// managed databases.
func (dm *DatabaseManager) SetQueryDiagnosticObserver(observer QueryDiagnosticObserver) {
	dm.mu.Lock()
	defer dm.mu.Unlock()
	if dm.serverDB != nil {
		dm.serverDB.SetQueryDiagnosticObserver(observer)
	}
	if dm.usersDB != nil {
		dm.usersDB.SetQueryDiagnosticObserver(observer)
	}
}

// NewDB creates a new database connection (single-database mode for direct use)
func NewDB(cfg *DatabaseConfig) (*DB, error) {
	if cfg == nil {
		cfg = DefaultDatabaseConfig()
	}

	db := &DB{
		driver: cfg.Driver,
		dsn:    cfg.DSN,
	}

	if err := db.connect(cfg); err != nil {
		return nil, err
	}

	return db, nil
}

// connect establishes database connection
func (db *DB) connect(cfg *DatabaseConfig) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	// Normalize driver name per AI.md PART 5
	normalizedDriver := normalizeDriver(cfg.Driver)
	db.driver = normalizedDriver

	var err error

	switch normalizedDriver {
	case "sqlite":
		// Keep writes on one immediate-transaction connection and reads in a
		// separate query-only pool.
		db.dsn = cfg.DSN
		if db.dsn == "" || db.dsn == ":memory:" {
			db.dsn = fmt.Sprintf("file:search-%d?mode=memory&cache=shared", time.Now().UnixNano())
		}
		db.db, err = sql.Open("sqlite", sqliteDSNWithPragmas(db.dsn)+"&_txlock=immediate")
		if err == nil {
			db.readDB, err = sql.Open("sqlite", sqliteDSNWithPragmas(db.dsn)+"&_pragma=query_only(1)")
		}
	case "libsql":
		// libSQL/Turso remote database
		db.db, err = sql.Open("libsql", cfg.DSN)
	default:
		// AI.md PART 10 lines 13482-13487 define exactly two backends: local
		// SQLite and remote libsql/Turso. No other driver is imported, so any
		// other name could only ever fail at sql.Open with a confusing
		// "unknown driver" - reject it here with the supported list instead.
		return fmt.Errorf("unsupported database driver: %s (supported: sqlite, libsql)", cfg.Driver)
	}

	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}

	// Configure independent SQLite write and read pools.
	db.applyPoolSettings(cfg)

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.db.PingContext(ctx); err != nil {
		// Close the handle the failed Ping left open; sql.Open succeeds
		// lazily, so returning here without Close leaks the pool.
		closeErr := db.db.Close()
		db.db = nil
		return fmt.Errorf("failed to ping database: %w", errors.Join(err, closeErr))
	}
	if db.readDB != nil {
		if err := verifySQLiteSetup(ctx, db.db, db.readDB, db.dsn); err != nil {
			_ = db.readDB.Close()
			_ = db.db.Close()
			return err
		}
	}

	db.ready = true
	return nil
}

// Close closes the database connection
func (db *DB) Close() error {
	db.mu.Lock()
	defer db.mu.Unlock()

	db.ready = false
	var errs []error
	if db.driver == "sqlite" && db.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, err := db.db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
		cancel()
		if err != nil && !strings.Contains(strings.ToLower(err.Error()), "no such pragma") {
			errs = append(errs, fmt.Errorf("checkpoint sqlite WAL: %w", err))
		}
	}
	if db.readDB != nil {
		if err := db.readDB.Close(); err != nil {
			errs = append(errs, err)
		}
		db.readDB = nil
	}
	activeDB := db.db
	if activeDB != nil {
		if err := activeDB.Close(); err != nil {
			errs = append(errs, err)
		}
		db.db = nil
	}
	if db.remoteDB != nil && db.remoteDB != activeDB {
		if err := db.remoteDB.Close(); err != nil {
			errs = append(errs, fmt.Errorf("remote database: %w", err))
		}
		db.remoteDB = nil
	}
	if db.mirror != nil {
		if db.mirror.db != activeDB && db.mirror.db != db.remoteDB {
			if err := db.mirror.close(); err != nil {
				errs = append(errs, fmt.Errorf("SQLite mirror: %w", err))
			}
		}
		db.mirror = nil
	}
	return errors.Join(errs...)
}

// IsReady returns true if database is ready
func (db *DB) IsReady() bool {
	db.mu.RLock()
	defer db.mu.RUnlock()
	return db.ready
}

// IsRemote returns true if using a remote database (not local SQLite)
// Per AI.md PART 5: remote databases (libsql/Turso) are supported in single-instance mode
func (db *DB) IsRemote() bool {
	db.mu.RLock()
	defer db.mu.RUnlock()
	// AI.md PART 10 defines exactly two backends: sqlite is local, libsql/Turso is remote
	return db.driver != "" && db.driver != "sqlite"
}

// IsDegraded reports whether the remote primary is unavailable and the local
// SQLite mirror is currently serving the database.
func (db *DB) IsDegraded() bool {
	db.mu.RLock()
	defer db.mu.RUnlock()
	return db.degraded
}

func (db *DB) IsMirrorSyncing() bool {
	db.mu.RLock()
	defer db.mu.RUnlock()
	return db.mirrorSyncing
}

func (db *DB) syncMirror(ctx context.Context) error {
	if db == nil || db.mirror == nil || db.remoteDB == nil {
		return nil
	}
	db.failoverMu.Lock()
	defer db.failoverMu.Unlock()
	probeContext, cancel := context.WithTimeout(ctx, TimeoutSimpleQuery)
	err := db.remoteDB.PingContext(probeContext)
	cancel()
	if err != nil {
		if db.activateMirror(err) {
			return err
		}
		return fmt.Errorf("remote database probe failed before mirror sync: %w", err)
	}
	db.mu.RLock()
	degraded := db.degraded
	db.mu.RUnlock()
	if !degraded {
		db.writeMu.Lock()
		defer db.writeMu.Unlock()
		return db.mirror.reconcile(ctx, db.remoteDB)
	}
	replayed, conflicts, err := db.mirror.replayJournal(ctx, db.remoteDB)
	if err != nil {
		return fmt.Errorf("replay local mirror journal: %w", err)
	}
	db.mu.Lock()
	db.mirrorSyncing = true
	db.mu.Unlock()
	db.writeMu.Lock()
	defer db.writeMu.Unlock()
	moreReplayed, moreConflicts, err := db.mirror.replayJournal(ctx, db.remoteDB)
	if err != nil {
		db.mu.Lock()
		db.mirrorSyncing = false
		db.mu.Unlock()
		return fmt.Errorf("finish mirror journal replay: %w", err)
	}
	replayed += moreReplayed
	conflicts += moreConflicts
	if err := db.mirror.fullSync(ctx, db.remoteDB); err != nil {
		db.mu.Lock()
		db.mirrorSyncing = false
		db.mu.Unlock()
		return fmt.Errorf("complete remote mirror sync: %w", err)
	}
	if err := recordMirrorRecovery(ctx, db.remoteDB, replayed, conflicts); err != nil {
		db.mu.Lock()
		db.mirrorSyncing = false
		db.mu.Unlock()
		return fmt.Errorf("record mirror recovery: %w", err)
	}
	db.mu.Lock()
	db.db = db.remoteDB
	db.degraded = false
	db.mirrorSyncing = false
	db.mu.Unlock()
	slog.Info("Database connection recovered, mirror synced", "conflicts", conflicts)
	db.reportMirrorEvent("database.recovered", nil, replayed, conflicts)
	return nil
}

func recordMirrorRecovery(ctx context.Context, remote *sql.DB, replayed, conflicts int) error {
	var table string
	for _, candidate := range []string{"srv_audit_log", "audit_log"} {
		if err := remote.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name=?`, candidate).Scan(&table); err == nil {
			break
		}
	}
	if table == "" {
		return errors.New("audit log table is unavailable")
	}
	details, err := json.Marshal(map[string]int{"replayed_writes": replayed, "conflicts": conflicts})
	if err != nil {
		return err
	}
	_, err = remote.ExecContext(ctx, `INSERT INTO `+quoteIdentifier(table)+` (id, actor_type, action, resource_type, details, severity, category) VALUES (?, 'system', 'database.recovered', 'database', ?, 'info', 'database')`, uuid.NewString(), string(details))
	return err
}

// Exec executes a query without returning rows
func (db *DB) Exec(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	return db.ExecWithTimeout(ctx, TimeoutWrite, query, args...)
}

// ExecWithTimeout executes a write with the caller-selected PART 10 timeout.
func (db *DB) ExecWithTimeout(ctx context.Context, timeout time.Duration, query string, args ...interface{}) (result sql.Result, err error) {
	started := time.Now()
	trackedByTransaction := false
	defer func() {
		if !trackedByTransaction {
			timing.AddDatabase(ctx, time.Since(started))
		}
	}()
	db.mu.RLock()
	if !db.ready {
		db.mu.RUnlock()
		return nil, fmt.Errorf("database not ready")
	}
	db.mu.RUnlock()
	trackedByTransaction = true
	err = db.WriteWithTimeout(ctx, timeout, func(tx Tx) error {
		var execErr error
		result, execErr = tx.ExecContext(ctx, query, args...)
		return execErr
	})
	return result, err
}

// Query executes a query that returns rows
func (db *DB) Query(ctx context.Context, query string, args ...interface{}) (*TimedRows, error) {
	return db.QueryWithTimeout(ctx, TimeoutSimpleQuery, query, args...)
}

// QueryWithTimeout executes a row query with the caller-selected PART 10
// timeout class. The deadline remains active until rows are closed.
func (db *DB) QueryWithTimeout(ctx context.Context, timeout time.Duration, query string, args ...interface{}) (rows *TimedRows, err error) {
	started := time.Now()
	defer func() {
		if err != nil {
			timing.AddDatabase(ctx, time.Since(started))
		}
		db.observeQuery(query, started, err)
	}()
	db.mu.RLock()
	if !db.ready {
		db.mu.RUnlock()
		return nil, fmt.Errorf("database not ready")
	}
	readDB := db.selectReadDBLocked(ctx, query)
	db.mu.RUnlock()
	queryCtx, cancel := context.WithTimeout(ctx, timeout)
	rawRows, queryErr := readDB.QueryContext(queryCtx, query, args...)
	if queryErr != nil && db.activateMirror(queryErr) {
		rawRows, queryErr = db.mirror.db.QueryContext(queryCtx, query, args...)
	}
	if queryErr != nil {
		cancel()
		err = queryErr
		db.observeDiagnostic(query, time.Since(started), 0, err)
		return nil, err
	}
	rows = &TimedRows{Rows: rawRows, cancel: cancel}
	rows.onDone = func(count int64, rowErr error) {
		timing.AddDatabase(ctx, time.Since(started))
		db.observeDiagnostic(query, time.Since(started), count, rowErr)
	}
	return rows, nil
}

// QueryRow executes a query that returns a single row
func (db *DB) QueryRow(ctx context.Context, query string, args ...interface{}) *TimedRow {
	return db.QueryRowWithTimeout(ctx, TimeoutSimpleQuery, query, args...)
}

// QueryRowWithTimeout executes a single-row query with the caller-selected
// PART 10 timeout class. Its deadline remains active until Scan completes.
func (db *DB) QueryRowWithTimeout(ctx context.Context, timeout time.Duration, query string, args ...interface{}) *TimedRow {
	started := time.Now()
	db.mu.RLock()
	readDB := db.selectReadDBLocked(ctx, query)
	db.mu.RUnlock()
	queryCtx, cancel := context.WithTimeout(ctx, timeout)
	row := &TimedRow{row: readDB.QueryRowContext(queryCtx, query, args...), cancel: cancel}
	if readDB == db.remoteDB {
		row.fallback = func(original error, destinations ...any) error {
			if !db.activateMirror(original) {
				return original
			}
			return db.mirror.db.QueryRowContext(queryCtx, query, args...).Scan(destinations...)
		}
	}
	row.observe = func(duration time.Duration, err error) {
		timing.AddDatabase(ctx, duration)
		db.observeQueryDuration(query, duration, err)
	}
	row.diagnose = func(count int64, err error) { db.observeDiagnostic(query, time.Since(started), count, err) }
	row.started = started
	return row
}

// SetQueryObserver configures the observer for database operations.
func (db *DB) SetQueryObserver(observer QueryObserver) {
	db.mu.Lock()
	db.queryObserver = observer
	db.mu.Unlock()
}

// SetQueryDiagnosticObserver configures the sanitized debug query observer.
func (db *DB) SetQueryDiagnosticObserver(observer QueryDiagnosticObserver) {
	db.mu.Lock()
	db.diagnosticObserver = observer
	db.mu.Unlock()
}

func (db *DB) observeQuery(query string, started time.Time, err error) {
	db.observeQueryDuration(query, time.Since(started), err)
}

func (db *DB) observeQueryDuration(query string, duration time.Duration, err error) {
	db.mu.RLock()
	observer := db.queryObserver
	db.mu.RUnlock()
	if observer == nil {
		return
	}
	operation, table := QueryMetricLabels(query)
	if operation != "" {
		observer(operation, table, duration, err)
	}
}

func (db *DB) observeDiagnostic(query string, duration time.Duration, rows int64, err error) {
	db.mu.RLock()
	observer := db.diagnosticObserver
	db.mu.RUnlock()
	if observer == nil {
		return
	}
	operation, table := QueryMetricLabels(query)
	observer(sanitizeDiagnosticQuery(query), operation, table, duration, rows, err)
}

func affectedRows(result sql.Result, operationErr error) int64 {
	if result == nil || operationErr != nil {
		return 0
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return -1
	}
	return rows
}

// SetBusyObserver configures the callback invoked when a write waited over one second.
func (db *DB) SetBusyObserver(observer func(time.Duration, string)) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.busyObserver = observer
}

// Write executes a short write transaction with bounded busy retries.
func (db *DB) Write(ctx context.Context, fn func(Tx) error) error {
	timeout := TimeoutTransaction
	if db.Driver() == "sqlite" {
		timeout = TimeoutWrite
	}
	return db.WriteWithTimeout(ctx, timeout, fn)
}

// WriteWithTimeout runs a single write transaction under an explicit budget.
func (db *DB) WriteWithTimeout(ctx context.Context, timeout time.Duration, fn func(Tx) error) error {
	if fn == nil {
		return errors.New("write callback is required")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	db.writeMu.Lock()
	defer db.writeMu.Unlock()
	if db.mirror != nil {
		db.mu.RLock()
		syncing := db.mirrorSyncing
		degraded := db.degraded
		remote := db.remoteDB
		active := db.db
		db.mu.RUnlock()
		if syncing {
			return ErrMirrorSyncing
		}
		if degraded {
			return db.writeToMirror(ctx, fn)
		}
		var capture *capturingTx
		err := db.writeOnceOn(ctx, active, func(raw *sql.Tx) error {
			capture = db.newCapturingTx(ctx, raw, false)
			if err := fn(capture); err != nil {
				return err
			}
			return nil
		})
		if err != nil && isRemoteConnectionError(err) && remote != nil && db.activateMirror(err) {
			return db.writeToMirror(ctx, fn)
		}
		if err != nil {
			return err
		}
		if capture != nil {
			if err := db.mirror.applyStatements(ctx, capture.statements); err != nil {
				db.mirror.invalidateTables(ctx, capture.changedTables())
				slog.Warn("remote database write succeeded but the local mirror update failed", "err", sanitizeMirrorError(err))
			}
		}
		return nil
	}
	return db.writeWithBusyRetry(ctx, fn)
}

func (db *DB) writeWithBusyRetry(ctx context.Context, fn func(Tx) error) error {
	var busyWait time.Duration
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		attemptStart := time.Now()
		err = db.writeOnce(ctx, func(tx *sql.Tx) error {
			return fn(observedTx{tx: tx, ctx: ctx, observe: db.observeQueryDuration, diagnose: db.observeDiagnostic})
		})
		if isSQLiteBusy(err) {
			busyWait += time.Since(attemptStart)
		}
		if !isSQLiteBusy(err) || attempt == 4 {
			break
		}
		wait := time.Duration(25<<attempt)*time.Millisecond + time.Duration(rand.Intn(25))*time.Millisecond
		waitStart := time.Now()
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			err = ctx.Err()
			attempt = 4
		}
		busyWait += time.Since(waitStart)
	}
	if busyWait > time.Second {
		caller := databaseWriteCaller()
		slog.Warn("db.busy", "wait_ms", busyWait.Milliseconds(), "caller", caller)
		db.mu.RLock()
		observer := db.busyObserver
		db.mu.RUnlock()
		if observer != nil {
			observer(busyWait, caller)
		}
	}
	return err
}

func (db *DB) newCapturingTx(ctx context.Context, raw *sql.Tx, journal bool) *capturingTx {
	return &capturingTx{
		observed: observedTx{tx: raw, ctx: ctx, observe: db.observeQueryDuration, diagnose: db.observeDiagnostic},
		raw:      raw, mirror: db.mirror, ctx: ctx, journal: journal,
		before: make(map[string]map[string]mirrorRow), changed: make(map[string]struct{}),
	}
}

func (db *DB) writeToMirror(ctx context.Context, fn func(Tx) error) error {
	return db.writeRawWithBusyRetry(ctx, func(raw *sql.Tx) error {
		captured := db.newCapturingTx(ctx, raw, true)
		if err := fn(captured); err != nil {
			return err
		}
		return db.mirror.journalChanges(ctx, raw, captured.before)
	})
}

func (db *DB) writeRawWithBusyRetry(ctx context.Context, fn func(*sql.Tx) error) error {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		err = db.writeOnceOn(ctx, db.mirror.db, fn)
		if !isSQLiteBusy(err) || attempt == 4 {
			return err
		}
		wait := time.Duration(25<<attempt)*time.Millisecond + time.Duration(rand.Intn(25))*time.Millisecond
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return err
}

func databaseWriteCaller() string {
	programCounters := make([]uintptr, 24)
	count := runtime.Callers(1, programCounters)
	frames := runtime.CallersFrames(programCounters[:count])
	for {
		frame, more := frames.Next()
		if frame.Function != "" && !strings.HasPrefix(frame.Function, "testing.") && !strings.HasPrefix(frame.Function, "runtime.") && !strings.HasPrefix(frame.Function, "github.com/apimgr/search/src/database.") {
			return frame.Function
		}
		if !more {
			break
		}
	}
	return "unknown"
}

func (db *DB) writeOnce(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := db.beginTx(ctx, nil)
	if err != nil {
		return err
	}
	return finishWriteTransaction(tx, fn)
}

func (db *DB) writeOnceOn(ctx context.Context, handle *sql.DB, fn func(*sql.Tx) error) error {
	if handle == nil {
		return errors.New("database handle is unavailable")
	}
	tx, err := handle.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	return finishWriteTransaction(tx, fn)
}

func finishWriteTransaction(tx *sql.Tx, fn func(*sql.Tx) error) error {
	committed := false
	defer func() {
		if !committed {
			if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
				slog.Warn("failed to roll back database transaction", "error", rollbackErr)
			}
		}
	}()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}

// isSQLiteBusy reports busy or locked errors, including extended SQLite codes.
func isSQLiteBusy(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToUpper(err.Error())
	return strings.Contains(message, "SQLITE_BUSY") || strings.Contains(message, "SQLITE_LOCKED") || strings.Contains(message, "DATABASE IS LOCKED")
}

func (db *DB) beginTx(ctx context.Context, options *sql.TxOptions) (*sql.Tx, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if !db.ready {
		return nil, fmt.Errorf("database not ready")
	}

	return db.db.BeginTx(ctx, options)
}

// Driver returns the database driver name
func (db *DB) Driver() string {
	return db.driver
}

// Read returns a read-only query surface over the store's read handle.
func (db *DB) Read(ctx context.Context) Reader {
	if ctx == nil || ctx.Err() != nil {
		return nil
	}
	db.mu.RLock()
	defer db.mu.RUnlock()
	store := func(handle *sql.DB) Reader {
		if handle == nil {
			return nil
		}
		return readStore{db: handle, owner: db, queryObserver: db.queryObserver, diagnosticObserver: db.diagnosticObserver}
	}
	if db.readDB != nil {
		return store(db.readDB)
	}
	if db.db == nil {
		return nil
	}
	return store(db.db)
}

// QueryMetricLabels returns a bounded operation/table pair for CRUD statements.
// Statements outside the supported query classes are excluded from query metrics.
func QueryMetricLabels(query string) (operation, table string) {
	query = stripLeadingSQLComments(strings.TrimSpace(query))
	parts := strings.Fields(strings.ToUpper(query))
	if len(parts) == 0 {
		return "", ""
	}
	operationAt := 0
	if parts[0] == "WITH" {
		for i, part := range parts[1:] {
			if part == "SELECT" || part == "INSERT" || part == "UPDATE" || part == "DELETE" {
				operationAt = i + 1
				break
			}
		}
	}
	operation = parts[operationAt]
	parts = parts[operationAt:]
	switch operation {
	case "SELECT", "DELETE":
		for i, part := range parts {
			if part == "FROM" && i+1 < len(parts) {
				return strings.ToLower(operation), cleanMetricTable(parts[i+1])
			}
		}
	case "INSERT", "REPLACE":
		for i, part := range parts {
			if part == "INTO" && i+1 < len(parts) {
				return "insert", cleanMetricTable(parts[i+1])
			}
		}
	case "UPDATE":
		if len(parts) > 1 {
			tableAt := 1
			if parts[1] == "OR" && len(parts) > 3 {
				tableAt = 3
			}
			return "update", cleanMetricTable(parts[tableAt])
		}
	}
	return "", ""
}

func stripLeadingSQLComments(query string) string {
	for {
		query = strings.TrimSpace(query)
		switch {
		case strings.HasPrefix(query, "--"):
			if end := strings.IndexByte(query, '\n'); end >= 0 {
				query = query[end+1:]
			} else {
				return ""
			}
		case strings.HasPrefix(query, "/*"):
			if end := strings.Index(query[2:], "*/"); end >= 0 {
				query = query[end+4:]
			} else {
				return ""
			}
		default:
			return query
		}
	}
}

func cleanMetricTable(table string) string {
	table = strings.Trim(table, "`\"[];,()")
	if _, name, ok := strings.Cut(table, "."); ok {
		table = name
	}
	return strings.ToLower(table)
}

// Stats returns connection-pool statistics without exposing the handle.
func (db *DB) Stats() sql.DBStats {
	db.mu.RLock()
	defer db.mu.RUnlock()
	if db.db == nil {
		return sql.DBStats{}
	}
	return db.db.Stats()
}

// SnapshotTo writes a consistent SQLite snapshot through the serialized write
// handle using VACUUM INTO, which includes committed WAL contents.
func (db *DB) SnapshotTo(ctx context.Context, destination string) error {
	db.mu.RLock()
	defer db.mu.RUnlock()
	if db.driver != "sqlite" || db.db == nil {
		return fmt.Errorf("SQLite snapshot requires an open SQLite database")
	}
	if destination == "" {
		return fmt.Errorf("SQLite snapshot destination is required")
	}
	if _, err := os.Stat(destination); err == nil {
		return fmt.Errorf("SQLite snapshot destination already exists")
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("check SQLite snapshot destination: %w", err)
	}
	snapshotCtx, cancel := context.WithTimeout(ctx, TimeoutBulk)
	defer cancel()
	if _, err := db.db.ExecContext(snapshotCtx, "VACUUM INTO ?", destination); err != nil {
		return fmt.Errorf("create SQLite snapshot: %w", err)
	}
	return nil
}

// Ping checks database connectivity
// CleanupExpiredAPITokens retains expired owner tokens so owners can still
// see them and choose to revoke them or change their expiry.
func (db *DB) CleanupExpiredAPITokens(ctx context.Context) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return 0, nil
}

func (db *DB) Ping(ctx context.Context) error {
	db.mu.RLock()
	handle := db.db
	ready := db.ready
	db.mu.RUnlock()
	if !ready || handle == nil {
		return fmt.Errorf("database not ready")
	}

	pingCtx, cancel := context.WithTimeout(ctx, TimeoutSimpleQuery)
	defer cancel()
	err := handle.PingContext(pingCtx)
	if err != nil && db.activateMirror(err) {
		return nil
	}
	return err
}

// Probe executes SELECT 1 against the write and read handles under the caller's
// deadline. A remote database has one handle, so it is queried once.
func (db *DB) Probe(ctx context.Context) error {
	db.mu.RLock()
	handle := db.db
	readHandle := db.readDB
	ready := db.ready
	db.mu.RUnlock()
	if !ready || handle == nil {
		return fmt.Errorf("database not ready")
	}
	probeCtx, cancel := context.WithTimeout(ctx, TimeoutSimpleQuery)
	defer cancel()
	var value int
	if err := handle.QueryRowContext(probeCtx, "SELECT 1").Scan(&value); err != nil {
		if db.activateMirror(err) {
			return nil
		}
		return fmt.Errorf("write handle probe: %w", err)
	}
	if readHandle != nil {
		if err := readHandle.QueryRowContext(probeCtx, "SELECT 1").Scan(&value); err != nil {
			return fmt.Errorf("read handle probe: %w", err)
		}
	}
	return nil
}
