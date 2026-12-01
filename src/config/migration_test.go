package config

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apimgr/search/src/database"
	"github.com/apimgr/search/src/security"
	"gopkg.in/yaml.v3"
)

func TestMigrateLegacySchedulerSchedulesAndTaskKeys(t *testing.T) {
	dir := t.TempDir()
	serverPath := filepath.Join(dir, "server.yml")
	contents := "server:\n  schedule:\n    database_check: '@every 3m'\n    unknown_task: '@daily'\n    disk_check:\n      - malformed\n  scheduler:\n    tasks:\n      backup_daily:\n        schedule: '@daily'\n        timeout: 2h\n        retention: 99\n"
	if err := os.WriteFile(serverPath, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := migrateConfigAreas(serverPath)
	if err != nil || !changed {
		t.Fatalf("migrateConfigAreas() = %t, %v; want changed migration", changed, err)
	}

	backup, err := os.ReadFile(serverPath + ".bak")
	if err != nil {
		t.Fatalf("read migration backup: %v", err)
	}
	if !strings.Contains(string(backup), "unknown_task") || !strings.Contains(string(backup), "malformed") {
		t.Fatalf("migration backup did not preserve unknown/malformed legacy schedules: %s", backup)
	}

	areaPath := filepath.Join(dir, "yaml.d", "maintenance.yml")
	area, err := yamlNodeFromConfig(areaPath)
	if err != nil {
		t.Fatalf("read migrated maintenance area: %v", err)
	}
	if got := configScalarValue(area, "server.scheduler.tasks.database_check.schedule"); got != "@every 3m" {
		t.Fatalf("migrated scalar schedule = %q, want %q", got, "@every 3m")
	}
	if got := configScalarValue(area, "server.scheduler.tasks.backup_daily.timeout"); got != "2h" {
		t.Fatalf("migrated timeout = %q, want 2h", got)
	}
	if configPathValue(area, "server.scheduler.tasks.backup_daily.retention") != nil {
		t.Fatal("legacy per-task retention was retained; retention belongs under server.backup.retention")
	}
	if configPathValue(area, "server.scheduler.tasks.unknown_task") != nil {
		t.Fatal("unknown scheduler task was migrated")
	}
}

func TestMigrateLegacyKeyDoesNotOverrideHigherPrecedenceCanonicalValue(t *testing.T) {
	dir := t.TempDir()
	dropInDir := filepath.Join(dir, "yaml.d")
	if err := os.MkdirAll(dropInDir, 0o700); err != nil {
		t.Fatal(err)
	}
	serverPath := filepath.Join(dir, "server.yml")
	if err := os.WriteFile(serverPath, []byte("server:\n  port: 64580\n  title: Migrated title\n  logging:\n    level: warn\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	canonicalPath := filepath.Join(dropInDir, "30-logs.yml")
	if err := os.WriteFile(canonicalPath, []byte("server:\n  logs:\n    level: error\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := migrateConfigAreas(serverPath); err != nil {
		t.Fatalf("migrateConfigAreas() error = %v", err)
	}
	server, err := yamlNodeFromConfig(serverPath)
	if err != nil {
		t.Fatalf("read server.yml: %v", err)
	}
	if got := configPathValue(server, "server.logging.level"); got != nil {
		t.Fatalf("legacy source value remains after canonical value won: %#v", got)
	}
	canonical, err := yamlNodeFromConfig(canonicalPath)
	if err != nil {
		t.Fatalf("read canonical drop-in: %v", err)
	}
	if got := configScalarValue(canonical, "server.logs.level"); got != "error" {
		t.Fatalf("higher-precedence canonical value = %q, want %q", got, "error")
	}
	branding, err := yamlNodeFromConfig(filepath.Join(dropInDir, "branding.yml"))
	if err != nil {
		t.Fatalf("read migrated branding drop-in: %v", err)
	}
	if got := configScalarValue(branding, "server.branding.title"); got != "Migrated title" {
		t.Fatalf("independent legacy key = %q, want migrated title", got)
	}
	if _, err := os.Stat(filepath.Join(dropInDir, "logging.yml")); !os.IsNotExist(err) {
		t.Fatalf("legacy value was materialized in logging.yml: err = %v", err)
	}
}

func TestMigrateLegacyHTTPSPortDropsLegacyValueWhenDropInSetsCanonicalPort(t *testing.T) {
	dir := t.TempDir()
	dropInDir := filepath.Join(dir, "yaml.d")
	if err := os.MkdirAll(dropInDir, 0o700); err != nil {
		t.Fatal(err)
	}
	serverPath := filepath.Join(dir, "server.yml")
	if err := os.WriteFile(serverPath, []byte("server:\n  port: 64580\n  https_port: 8443\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	canonicalPath := filepath.Join(dropInDir, "30-network.yml")
	if err := os.WriteFile(canonicalPath, []byte("server:\n  port: 8080\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := migrateConfigAreas(serverPath); err != nil {
		t.Fatalf("migrateConfigAreas() error = %v", err)
	}
	server, err := yamlNodeFromConfig(serverPath)
	if err != nil {
		t.Fatalf("read server.yml: %v", err)
	}
	if got := configPathValue(server, "server.https_port"); got != nil {
		t.Fatalf("legacy https_port remains despite canonical port: %#v", got)
	}
	canonical, err := yamlNodeFromConfig(canonicalPath)
	if err != nil {
		t.Fatalf("read canonical drop-in: %v", err)
	}
	if got := configPathValue(canonical, "server.port"); got == nil || got.Value != "8080" {
		t.Fatalf("canonical port = %#v, want 8080", got)
	}
}

func TestMigrateConfigAreasMovesLegacyAndSecrets(t *testing.T) {
	dir := t.TempDir()
	dropInDir := filepath.Join(dir, "yaml.d")
	if err := os.MkdirAll(dropInDir, 0o700); err != nil {
		t.Fatal(err)
	}
	serverPath := filepath.Join(dir, "server.yml")
	contents := "server:\n  port: 8080\n  token: operator-token\n  title: Legacy title\n  web:\n    csp:\n      frame_src_extra: https://frame.example\n  metrics:\n    endpoint: /old-metrics\nsearch:\n  safe_search: true\n"
	if err := os.WriteFile(serverPath, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dropInDir, "branding.yml"), []byte("server:\n  branding:\n    title: Existing title\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := migrateConfigAreas(serverPath)
	if err != nil || !changed {
		t.Fatalf("migrateConfigAreas() = %v, %v", changed, err)
	}
	server, err := os.ReadFile(serverPath)
	if err != nil {
		t.Fatal(err)
	}
	const expectedHeader = "# This node only: listen, identity, database, cache, ssl. The rest is in yaml.d/ and credentials are in secrets.yml."
	if !strings.HasPrefix(string(server), expectedHeader) {
		t.Fatalf("server header missing: %s", server)
	}
	if strings.Contains(string(server), "token:") || strings.Contains(string(server), "title:") || strings.Contains(string(server), "metrics:") {
		t.Fatalf("moved keys remain in server.yml: %s", server)
	}
	backup, err := os.Stat(serverPath + ".bak")
	if err != nil || backup.Mode().Perm() != 0o600 {
		t.Fatalf("migration backup mode = %v, err = %v", backup, err)
	}
	branding, err := os.ReadFile(filepath.Join(dropInDir, "branding.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var brandingConfig struct {
		Server struct {
			Branding struct {
				Title string `yaml:"title"`
			} `yaml:"branding"`
		} `yaml:"server"`
	}
	if err := yaml.Unmarshal(branding, &brandingConfig); err != nil {
		t.Fatal(err)
	}
	if brandingConfig.Server.Branding.Title != "Existing title" {
		t.Fatalf("existing area value lost: %s", branding)
	}
	secrets, err := os.ReadFile(filepath.Join(dir, "secrets.yml"))
	if err != nil || !strings.Contains(string(secrets), "operator-token") {
		t.Fatalf("operator token not moved to secrets.yml: %s, err %v", secrets, err)
	}
	web, err := os.ReadFile(filepath.Join(dropInDir, "web.yml"))
	if err != nil || !strings.Contains(string(web), "frame_src_extra") {
		t.Fatalf("legacy server.web not moved to web.yml: %s, err %v", web, err)
	}
}

func TestMigrateEncryptedLegacyDNSCredentialsIntoFlatSecretMap(t *testing.T) {
	dir := t.TempDir()
	serverPath := filepath.Join(dir, "server.yml")
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	ciphertext, err := security.EncryptAESGCM(key, []byte(`{"CF_DNS_API_TOKEN":"legacy-provider-token"}`))
	if err != nil {
		t.Fatalf("encrypt legacy fixture: %v", err)
	}
	contents := "server:\n  port: 64580\n  security:\n    encryption_key: " + key + "\n  ssl:\n    letsencrypt:\n      provider: cloudflare\n      credentials_encrypted: enc:v1:" + ciphertext + "\n"
	if err := os.WriteFile(serverPath, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := migrateConfigAreas(serverPath)
	if err != nil || !changed {
		t.Fatalf("migrateConfigAreas() = %t, %v", changed, err)
	}
	server, err := os.ReadFile(serverPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(server), "credentials_encrypted") || strings.Contains(string(server), "legacy-provider-token") {
		t.Fatalf("legacy credential remains in server.yml: %s", server)
	}
	secrets, err := os.ReadFile(filepath.Join(dir, "secrets.yml"))
	if err != nil {
		t.Fatalf("read migrated secrets.yml: %v", err)
	}
	var migrated struct {
		Server struct {
			SSL struct {
				LetsEncrypt struct {
					DNSCredentials map[string]string `yaml:"dns_credentials"`
				} `yaml:"letsencrypt"`
			} `yaml:"ssl"`
		} `yaml:"server"`
	}
	if err := yaml.Unmarshal(secrets, &migrated); err != nil {
		t.Fatalf("decode migrated secrets.yml: %v", err)
	}
	stored := migrated.Server.SSL.LetsEncrypt.DNSCredentials["CF_DNS_API_TOKEN"]
	if !strings.HasPrefix(stored, "enc:v1:") || strings.Contains(string(secrets), "legacy-provider-token") {
		t.Fatalf("DNS credential was not encrypted at rest: %s", secrets)
	}
	plaintext, err := security.DecryptAESGCM(key, strings.TrimPrefix(stored, "enc:v1:"))
	if err != nil || string(plaintext) != "legacy-provider-token" {
		t.Fatalf("decrypt migrated DNS credential = %q, %v", plaintext, err)
	}
}

func TestMigrateEncryptedLegacyDNSCredentialsPreservesSourceOnFailure(t *testing.T) {
	dir := t.TempDir()
	serverPath := filepath.Join(dir, "server.yml")
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	contents := "server:\n  port: 64580\n  security:\n    encryption_key: " + key + "\n  ssl:\n    letsencrypt:\n      provider: cloudflare\n      credentials_encrypted: enc:v1:not-valid-ciphertext\n"
	if err := os.WriteFile(serverPath, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	if changed, err := migrateConfigAreas(serverPath); err == nil || changed {
		t.Fatalf("migrateConfigAreas() = %t, %v, want preserved migration failure", changed, err)
	}
	current, err := os.ReadFile(serverPath)
	if err != nil {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(serverPath + ".bak")
	if err != nil {
		t.Fatalf("read preserved backup: %v", err)
	}
	if string(current) != contents || string(backup) != contents {
		t.Fatalf("failed migration changed source or backup; current=%q backup=%q", current, backup)
	}
}

func TestLoadMigratesWebSettingsToCanonicalRoot(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "server.yml")
	contents := `server:
  port: 64580
  web:
    announcements:
      enabled: false
    cors: https://legacy.example.test
    cookie_consent:
      message: Custom consent message
      policy_url: /custom-privacy
    robots:
      allow: [/custom]
    security:
      contact: security@example.test
`
	if err := os.WriteFile(configPath, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	if migrated, err := migrateConfigAreas(configPath); err != nil || !migrated {
		t.Fatalf("migrateConfigAreas() = %t, %v, want migration", migrated, err)
	}

	cfg, err := LoadServerConfigFromFile(configPath)
	if err != nil {
		t.Fatalf("LoadServerConfigFromFile() error = %v", err)
	}
	if cfg.Web.Announcements.Enabled {
		t.Fatal("web.announcements.enabled = true, want migrated false")
	}
	if cfg.Web.CORS != "https://legacy.example.test" {
		t.Fatalf("web.cors = %q, want migrated CORS fallback", cfg.Web.CORS)
	}
	if got := cfg.Server.CORS.AllowedOrigins; len(got) != 1 || got[0] != "https://legacy.example.test" {
		t.Fatalf("server.cors.allowed_origins = %#v, want migrated fallback origin", got)
	}
	if len(cfg.Web.Robots.Allow) != 1 || cfg.Web.Robots.Allow[0] != "/custom" {
		t.Fatalf("web.robots.allow = %#v, want [/custom]", cfg.Web.Robots.Allow)
	}
	if cfg.Web.Security.Contact != "security@example.test" {
		t.Fatalf("web.security.contact = %q, want migrated contact", cfg.Web.Security.Contact)
	}
	if cfg.Server.Privacy.Consent.Message != "Custom consent message" {
		t.Fatalf("server.privacy.consent.message = %q, want migrated message", cfg.Server.Privacy.Consent.Message)
	}
	if cfg.Server.Privacy.Consent.Policy.URL != "/custom-privacy" {
		t.Fatalf("server.privacy.consent.policy.url = %q, want migrated URL", cfg.Server.Privacy.Consent.Policy.URL)
	}
}

func TestLoadDefaultsCORSOriginsToWildcard(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "server.yml")
	if err := os.WriteFile(configPath, []byte("server:\n  port: 64580\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadServerConfigFromFile(configPath)
	if err != nil {
		t.Fatalf("LoadServerConfigFromFile() error = %v", err)
	}
	if got := cfg.Server.CORS.AllowedOrigins; len(got) != 1 || got[0] != "*" {
		t.Fatalf("server.cors.allowed_origins = %#v, want [*]", got)
	}
}

func TestMigrateRemovedGeoIPSettingsAndPreserveComplianceUnknownKeyInServerYML(t *testing.T) {
	dir := t.TempDir()
	serverPath := filepath.Join(dir, "server.yml")
	contents := `server:
  port: 64580
  geoip:
    enabled: false
    dir: /old/geoip
    databases:
      country: true
    deny_countries: [CN]
  compliance:
    enabled: true
    gdpr: false
`
	if err := os.WriteFile(serverPath, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := migrateConfigAreas(serverPath)
	if err != nil || !changed {
		t.Fatalf("migrateConfigAreas() = %v, %v", changed, err)
	}

	security, err := os.ReadFile(filepath.Join(dir, "yaml.d", "security.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(security), "enabled:") || !strings.Contains(string(security), "deny_countries") {
		t.Fatalf("supported GeoIP settings were not preserved: %s", security)
	}
	if strings.Contains(string(security), "dir:") || strings.Contains(string(security), "databases:") || strings.Contains(string(security), "enabled:") {
		t.Fatalf("removed GeoIP settings remained after migration: %s", security)
	}
	privacy, err := os.ReadFile(filepath.Join(dir, "yaml.d", "privacy.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(privacy), "enabled: true") || !strings.Contains(string(privacy), "gdpr: false") {
		t.Fatalf("unmapped compliance key or standard was changed: %s", privacy)
	}
}

func TestMigrateRemovedWebLLMSEnabledSetting(t *testing.T) {
	dir := t.TempDir()
	serverPath := filepath.Join(dir, "server.yml")
	contents := "server:\n  port: 64580\nweb:\n  llms:\n    enabled: true\n"
	if err := os.WriteFile(serverPath, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := migrateConfigAreas(serverPath)
	if err != nil || !changed {
		t.Fatalf("migrateConfigAreas() = %t, %v, want removed legacy setting", changed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "yaml.d", "web.yml")); !os.IsNotExist(err) {
		t.Fatalf("removed web.llms.enabled setting was written to web.yml: err = %v", err)
	}
	server, err := yamlNodeFromConfig(serverPath)
	if err != nil {
		t.Fatalf("read migrated server.yml: %v", err)
	}
	if configPathValue(server, "web.llms.enabled") != nil {
		t.Fatal("removed web.llms.enabled setting remained in server.yml")
	}
}

func TestMigrateRemovedGeoIPSettingsFromDropIns(t *testing.T) {
	dir := t.TempDir()
	dropInDir := filepath.Join(dir, "yaml.d")
	if err := os.MkdirAll(dropInDir, 0o700); err != nil {
		t.Fatal(err)
	}
	serverPath := filepath.Join(dir, "server.yml")
	if err := os.WriteFile(serverPath, []byte("server:\n  port: 64580\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dropInDir, "security.yml"), []byte("server:\n  geoip:\n    enabled: true\n    dir: /old/geoip\n    databases:\n      country: true\n    allow_countries: [US]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dropInDir, "privacy.yml"), []byte("server:\n  compliance:\n    enabled: true\n    hipaa: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := migrateConfigAreas(serverPath)
	if err != nil || !changed {
		t.Fatalf("migrateConfigAreas() = %v, %v", changed, err)
	}

	security, err := os.ReadFile(filepath.Join(dropInDir, "security.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(security), "dir:") || strings.Contains(string(security), "databases:") || strings.Contains(string(security), "enabled:") {
		t.Fatalf("removed GeoIP settings remained in drop-in: %s", security)
	}
	if !strings.Contains(string(security), "allow_countries") {
		t.Fatalf("supported GeoIP settings were lost from drop-in: %s", security)
	}
	privacy, err := os.ReadFile(filepath.Join(dropInDir, "privacy.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(privacy), "enabled: true") || !strings.Contains(string(privacy), "hipaa: false") {
		t.Fatalf("unmapped compliance key or standard changed in drop-in: %s", privacy)
	}
}

func TestMigrateTopLevelCLIConfigToMaintenanceArea(t *testing.T) {
	dir := t.TempDir()
	dropInDir := filepath.Join(dir, "yaml.d")
	if err := os.MkdirAll(dropInDir, 0o700); err != nil {
		t.Fatal(err)
	}
	serverPath := filepath.Join(dir, "server.yml")
	if err := os.WriteFile(serverPath, []byte("server:\n  cluster:\n    enabled: true\ncli:\n  binary_download:\n    dir: /data/search/cli\n    require_auth: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := migrateConfigAreas(serverPath)
	if err != nil || !changed {
		t.Fatalf("migrateConfigAreas() = %v, %v", changed, err)
	}
	server, err := os.ReadFile(serverPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(server), "binary_download:") {
		t.Fatalf("CLI settings remained in server.yml: %s", server)
	}
	if strings.Contains(string(server), "cluster:") {
		t.Fatalf("unsupported cluster setting remained in server.yml: %s", server)
	}
	app, err := os.ReadFile(filepath.Join(dropInDir, "app.yml"))
	if err == nil && strings.Contains(string(app), "cluster:") {
		t.Fatalf("unsupported cluster setting was routed to app.yml: %s", app)
	}
	maintenance, err := os.ReadFile(filepath.Join(dropInDir, "maintenance.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(maintenance), "cli:") || !strings.Contains(string(maintenance), "binary_download:") || !strings.Contains(string(maintenance), "require_auth: true") {
		t.Fatalf("CLI settings not migrated to maintenance.yml: %s", maintenance)
	}
}

func TestMigrateUnassignedServerSectionToAppArea(t *testing.T) {
	dir := t.TempDir()
	dropInDir := filepath.Join(dir, "yaml.d")
	if err := os.MkdirAll(dropInDir, 0o700); err != nil {
		t.Fatal(err)
	}
	serverPath := filepath.Join(dir, "server.yml")
	if err := os.WriteFile(serverPath, []byte("server:\n  auth:\n    enabled: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := migrateConfigAreas(serverPath)
	if err != nil || !changed {
		t.Fatalf("migrateConfigAreas() = %v, %v", changed, err)
	}
	app, err := os.ReadFile(filepath.Join(dropInDir, "app.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(app), "auth:") || !strings.Contains(string(app), "enabled: false") {
		t.Fatalf("unassigned project section was not migrated to app.yml: %s", app)
	}
	if _, err := os.Stat(filepath.Join(dropInDir, "accounts.yml")); !os.IsNotExist(err) {
		t.Fatalf("unexpected non-spec area file accounts.yml: err = %v", err)
	}
}

func TestImportLegacyAppSecretStoresBeforeRemovingConfigValue(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "server.yml")
	const legacySecret = "legacy-installation-secret"
	const legacyPreviousSecret = "legacy-previous-installation-secret"
	const legacyPreviousExpires = "2026-12-01T00:00:00Z"
	const legacyPreviousKey = "legacy-previous-encryption-key"
	if err := os.WriteFile(configPath, []byte("server:\n  security:\n    installation_secret: "+legacySecret+"\n    installation_secret_previous: "+legacyPreviousSecret+"\n    installation_secret_previous_expires: "+legacyPreviousExpires+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secrets.yml"), []byte("server:\n  security:\n    encryption_key_previous: "+legacyPreviousKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dbManager, err := database.NewDatabaseManager(&database.DatabaseConfig{
		Driver:  "sqlite",
		DataDir: filepath.Join(dir, "db"),
		MaxOpen: 1,
		MaxIdle: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer dbManager.Close()
	if err := database.InitSchema(context.Background(), dbManager); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadServerConfigFromFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.ImportLegacyAppSecrets(context.Background(), dbManager.ServerDB()); err != nil {
		t.Fatal(err)
	}
	stored, err := database.GetSecret(context.Background(), dbManager.ServerDB(), "installation_secret")
	if err != nil || stored.Value != legacySecret {
		t.Fatalf("stored installation secret = %#v, err %v", stored, err)
	}
	storedPrevious, err := database.GetSecret(context.Background(), dbManager.ServerDB(), "encryption_key_previous")
	if err != nil || storedPrevious.Value != legacyPreviousKey {
		t.Fatalf("stored previous encryption key = %#v, err %v", storedPrevious, err)
	}
	storedInstallationPrevious, err := database.GetSecret(context.Background(), dbManager.ServerDB(), "installation_secret_previous")
	if err != nil || storedInstallationPrevious.Value != legacyPreviousSecret {
		t.Fatalf("stored previous installation secret = %#v, err %v", storedInstallationPrevious, err)
	}
	storedInstallationUntil, err := database.GetSecret(context.Background(), dbManager.ServerDB(), "installation_secret_previous_until")
	if err != nil || storedInstallationUntil.Value != legacyPreviousExpires {
		t.Fatalf("stored previous installation expiry = %#v, err %v", storedInstallationUntil, err)
	}
	if cfg.Server.Security.InstallationSecretPrevious != legacyPreviousSecret || cfg.Server.Security.InstallationSecretPreviousExpires != legacyPreviousExpires {
		t.Fatalf("runtime installation rotation state = (%q, %q)", cfg.Server.Security.InstallationSecretPrevious, cfg.Server.Security.InstallationSecretPreviousExpires)
	}
	remaining, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(remaining), legacySecret) {
		t.Fatalf("legacy secret remained in config after database import: %s", remaining)
	}
	remaining, err = os.ReadFile(filepath.Join(dir, "secrets.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(remaining), legacyPreviousKey) {
		t.Fatalf("legacy secret remained in secrets.yml after database import: %s", remaining)
	}
}

func TestMigrateLegacyHTTPSPort(t *testing.T) {
	for _, test := range []struct {
		name, input, want string
	}{
		{name: "folds single port", input: "server:\n  port: 8080\n  https_port: 8443\n", want: "port: \"8080,8443\""},
		{name: "keeps dual port", input: "server:\n  port: \"8080,9443\"\n  https_port: 8443\n", want: "port: \"8080,9443\""},
	} {
		t.Run(test.name, func(t *testing.T) {
			var document yaml.Node
			if err := yaml.Unmarshal([]byte(test.input), &document); err != nil {
				t.Fatal(err)
			}
			if !migrateLegacyHTTPSPort(&document) {
				t.Fatal("expected legacy port migration")
			}
			encoded, err := yaml.Marshal(&document)
			if err != nil {
				t.Fatal(err)
			}
			port := mappingValue(mappingValue(configYAMLRoot(&document), "server"), "port")
			if port == nil || port.Value != strings.Trim(test.want[len("port: "):], `"`) || port.Tag != "!!str" || strings.Contains(string(encoded), "https_port") {
				t.Fatalf("unexpected migrated config: %s", encoded)
			}
		})
	}
}
