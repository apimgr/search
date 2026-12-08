package i18n

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// usedKeyPattern matches a translation key at a call site in a Go template
// ({{t "some.key"}}) or in client JavaScript (t('some.key') / t("some.key")).
// It deliberately requires the quotes, so prose in the surrounding markup is
// not mistaken for a key.
var usedKeyPattern = regexp.MustCompile(`(?:\bt\(|\{\{t\s+)"([a-zA-Z0-9_]+(?:\.[a-zA-Z0-9_]+)+)"`)

// TestTemplateTranslationKeysExist is the guard against the widgets_ui
// regression: a translation key referenced from a Go template or client
// JavaScript file but absent from en.json. The failure mode is silent and
// visible only in the browser — the JS t() calls have inline English
// fallbacks, and a Go template renders the raw dotted key because Go has no
// such fallback.
//
// TestKeyConsistency does not catch this: it compares en.json against the
// other locale files, so a key that is missing everywhere is consistent and
// passes. This walks the actual call sites instead.
func TestTemplateTranslationKeysExist(t *testing.T) {
	enData, err := fs.ReadFile(LocalesFS(), "locales/en.json")
	if err != nil {
		t.Fatalf("cannot read en.json: %v", err)
	}
	var enRaw interface{}
	if err := json.Unmarshal(enData, &enRaw); err != nil {
		t.Fatalf("cannot parse en.json: %v", err)
	}
	known := make(map[string]string)
	flattenTranslations("", enRaw, known)

	// Roots are relative to src/, resolved from the package directory
	// (src/common/i18n) so the test does not depend on the working directory.
	const (
		templateRoot = "../../server/template"
		staticRoot   = "../../server/static"
	)

	// Maps a key to the call sites that reference it, for the error message.
	used := make(map[string][]string)

	collect := func(root, exts string) {
		if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				// A missing root is not this test's failure to report.
				return nil
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), "node_modules") || d.Name() == "vendor" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, exts) {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(filepath.Join("..", ".."), path)
			for _, m := range usedKeyPattern.FindAllStringSubmatch(string(b), -1) {
				used[m[1]] = append(used[m[1]], filepath.ToSlash(rel))
			}
			return nil
		}); err != nil {
			t.Errorf("walk translation call-site root %s: %v", root, err)
		}
	}
	collect(templateRoot, ".tmpl")
	collect(staticRoot, ".js")

	if len(used) == 0 {
		t.Fatal("no translation call sites were found; the scan patterns are stale")
	}

	keys := make([]string, 0, len(used))
	for k := range used {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var missing []string
	for _, k := range keys {
		if _, ok := known[k]; !ok {
			missing = append(missing, k+" (used in "+strings.Join(used[k], ", ")+")")
		}
	}
	if len(missing) > 0 {
		t.Errorf("%d translation key(s) are referenced but absent from en.json:\n  %s",
			len(missing), strings.Join(missing, "\n  "))
	}
}

// TestGoTranslationKeysExist checks literal keys passed to translation helpers
// throughout production Go source, not only the server CLI's known files.
func TestGoTranslationKeysExist(t *testing.T) {
	enData, err := fs.ReadFile(LocalesFS(), "locales/en.json")
	if err != nil {
		t.Fatalf("cannot read en.json: %v", err)
	}
	var enRaw interface{}
	if err := json.Unmarshal(enData, &enRaw); err != nil {
		t.Fatalf("cannot parse en.json: %v", err)
	}
	known := make(map[string]string)
	flattenTranslations("", enRaw, known)

	const sourceRoot = "../.."
	fset := token.NewFileSet()
	used := make(map[string][]string)
	if err := filepath.WalkDir(sourceRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "node_modules", "vendor", "binaries":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(filepath.Join("..", ".."), path)
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			argIndex := goTranslationKeyArgument(call.Fun, len(call.Args))
			if argIndex < 0 || argIndex >= len(call.Args) {
				return true
			}
			literal, ok := call.Args[argIndex].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			key, err := strconv.Unquote(literal.Value)
			if err == nil {
				if isClientCLITranslation(call.Fun) {
					key = clientCLITranslationKey(key)
				}
			}
			if err == nil && strings.Contains(key, ".") {
				used[key] = append(used[key], filepath.ToSlash(rel))
			}
			return true
		})
		return nil
	}); err != nil {
		t.Fatalf("walk Go translation call sites: %v", err)
	}
	if len(used) == 0 {
		t.Fatal("no Go translation call sites were found; the scan patterns are stale")
	}

	var missing []string
	for key, paths := range used {
		if _, ok := known[key]; !ok {
			missing = append(missing, key+" (used in "+strings.Join(paths, ", ")+")")
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Errorf("%d Go translation key(s) are absent from en.json:\n  %s", len(missing), strings.Join(missing, "\n  "))
	}
}

func TestLocaleFilesDoNotUsePrintfPlaceholders(t *testing.T) {
	files, err := fs.ReadDir(LocalesFS(), "locales")
	if err != nil {
		t.Fatal(err)
	}
	printfPlaceholder := regexp.MustCompile(`%[#+\- 0]*[0-9]*(\.[0-9]+)?[a-zA-Z]`)
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		data, err := fs.ReadFile(LocalesFS(), "locales/"+file.Name())
		if err != nil {
			t.Errorf("read %s: %v", file.Name(), err)
			continue
		}
		var raw interface{}
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Errorf("parse %s: %v", file.Name(), err)
			continue
		}
		flattened := make(map[string]string)
		flattenTranslations("", raw, flattened)
		for key, value := range flattened {
			if printfPlaceholder.MatchString(value) {
				t.Errorf("%s: %q contains a printf placeholder; use named tokens", file.Name(), key)
			}
		}
	}
}

func TestProductionTranslationCallsUseNamedArguments(t *testing.T) {
	const sourceRoot = "../.."
	fset := token.NewFileSet()
	if err := filepath.WalkDir(sourceRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "node_modules", "vendor", "binaries":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (selector.Sel.Name != "T" && selector.Sel.Name != "RequestString") {
				return true
			}
			if len(call.Args) > 2 {
				position := fset.Position(call.Pos())
				t.Errorf("%s: positional translation arguments are forbidden; use Tf/RequestFormat", position)
			}
			return true
		})
		return nil
	}); err != nil {
		t.Fatalf("walk production translation call sites: %v", err)
	}
}

func isClientCLITranslation(function ast.Expr) bool {
	identifier, ok := function.(*ast.Ident)
	return ok && (identifier.Name == "localizedCLIText" || identifier.Name == "localizedCLITextf")
}

func clientCLITranslationKey(source string) string {
	switch source {
	case "Error:":
		return "common.error"
	case "Preferences updated":
		return "common.saved"
	}
	var slug strings.Builder
	lastUnderscore := false
	for _, char := range strings.ToLower(source) {
		if slug.Len() >= 48 {
			break
		}
		if char >= 'a' && char <= 'z' || char >= '0' && char <= '9' {
			slug.WriteRune(char)
			lastUnderscore = false
			continue
		}
		if slug.Len() > 0 && !lastUnderscore {
			slug.WriteByte('_')
			lastUnderscore = true
		}
	}
	prefix := strings.Trim(slug.String(), "_")
	if prefix == "" {
		prefix = "text"
	}
	digest := sha256.Sum256([]byte(source))
	return "client.cli." + prefix + "_" + hex.EncodeToString(digest[:6])
}

func goTranslationKeyArgument(function ast.Expr, argumentCount int) int {
	switch fn := function.(type) {
	case *ast.Ident:
		switch fn.Name {
		case "serverCLIText", "serverCLITf", "apiDiagnostic", "t", "tf", "localizedCLIText", "localizedCLITextf":
			return 0
		}
	case *ast.SelectorExpr:
		if fn.Sel.Name != "T" && fn.Sel.Name != "Tf" && fn.Sel.Name != "TDefault" && fn.Sel.Name != "TfDefault" && fn.Sel.Name != "RequestString" {
			return -1
		}
		if fn.Sel.Name == "TDefault" || fn.Sel.Name == "TfDefault" {
			return 0
		}
		if receiver, ok := fn.X.(*ast.Ident); ok && receiver.Name == "t" {
			return 0
		}
		if argumentCount > 1 {
			return 1
		}
		if argumentCount == 1 && (fn.Sel.Name == "T" || fn.Sel.Name == "Tf") {
			return 0
		}
	}
	return -1
}

func TestOwnerTokenTranslationsExistInEveryLocale(t *testing.T) {
	keys := []string{
		"preferences.owner_tokens.heading",
		"preferences.owner_tokens.primary_token",
		"preferences.owner_tokens.linked_tokens",
		"preferences.owner_tokens.reveal_notice",
		"preferences.owner_tokens.reveal_primary",
		"preferences.owner_tokens.rotate_primary",
		"preferences.owner_tokens.rotate_primary_confirm",
		"preferences.owner_tokens.rotate_linked_confirm",
		"preferences.owner_tokens.create_linked",
		"preferences.owner_tokens.restore_description",
		"preferences.owner_tokens.restore_existing",
		"preferences.owner_tokens.restore_owner",
		"preferences.owner_tokens.revoke_linked_confirm",
		"preferences.owner_tokens.primary_revealed",
		"preferences.owner_tokens.primary_created",
		"preferences.owner_tokens.primary_rotated",
		"preferences.owner_tokens.linked_created",
		"preferences.owner_tokens.linked_revealed",
		"preferences.owner_tokens.linked_rotated",
		"preferences.owner_tokens.expiry_7d",
		"preferences.owner_tokens.expiry_30d",
		"preferences.owner_tokens.expiry_90d",
		"preferences.owner_tokens.expiry_1y",
	}
	locales, err := fs.ReadDir(LocalesFS(), "locales")
	if err != nil {
		t.Fatalf("cannot read locales: %v", err)
	}
	for _, locale := range locales {
		if locale.IsDir() || !strings.HasSuffix(locale.Name(), ".json") {
			continue
		}
		data, err := fs.ReadFile(LocalesFS(), "locales/"+locale.Name())
		if err != nil {
			t.Errorf("%s: cannot read locale: %v", locale.Name(), err)
			continue
		}
		var raw interface{}
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Errorf("%s: cannot parse locale: %v", locale.Name(), err)
			continue
		}
		translations := make(map[string]string)
		flattenTranslations("", raw, translations)
		for _, key := range keys {
			value, ok := translations[key]
			if !ok {
				t.Errorf("%s: missing owner-token translation %q", locale.Name(), key)
			} else if locale.Name() != "en.json" && value == key {
				t.Errorf("%s: owner-token translation %q is untranslated", locale.Name(), key)
			}
		}
	}
}

func TestWeatherGeolocationTranslationsExistInEveryLocale(t *testing.T) {
	keys := []string{
		"widgets_ui.settings_weather_fetch_location",
		"widgets_ui.settings_weather_location_opted_in",
		"widgets_ui.settings_weather_location_privacy",
		"widgets_ui.notes_storage_error",
		"privacy.weather_geolocation_notice",
	}
	locales, err := fs.ReadDir(LocalesFS(), "locales")
	if err != nil {
		t.Fatalf("cannot read locales: %v", err)
	}
	for _, locale := range locales {
		if locale.IsDir() || !strings.HasSuffix(locale.Name(), ".json") {
			continue
		}
		data, err := fs.ReadFile(LocalesFS(), "locales/"+locale.Name())
		if err != nil {
			t.Errorf("%s: cannot read locale: %v", locale.Name(), err)
			continue
		}
		var raw interface{}
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Errorf("%s: cannot parse locale: %v", locale.Name(), err)
			continue
		}
		translations := make(map[string]string)
		flattenTranslations("", raw, translations)
		for _, key := range keys {
			value, ok := translations[key]
			if !ok {
				t.Errorf("%s: missing weather geolocation translation %q", locale.Name(), key)
			} else if value == key {
				t.Errorf("%s: weather geolocation translation %q is untranslated", locale.Name(), key)
			}
		}
	}
}

func TestServerTorCLITranslationsExistInEveryLocale(t *testing.T) {
	keys := []string{
		"server_cli.tor.address", "server_cli.tor.address_unknown", "server_cli.tor.applied_vanity",
		"server_cli.tor.bootstrap", "server_cli.tor.check_progress", "server_cli.tor.circuit_established",
		"server_cli.tor.config_invalid", "server_cli.tor.config_missing", "server_cli.tor.config_path",
		"server_cli.tor.config_valid", "server_cli.tor.confirm_apply_vanity", "server_cli.tor.confirm_import",
		"server_cli.tor.confirm_regenerate", "server_cli.tor.error", "server_cli.tor.help_import_keys",
		"server_cli.tor.help_regenerate", "server_cli.tor.help_restart", "server_cli.tor.help_status",
		"server_cli.tor.help_subcommands", "server_cli.tor.help_usage", "server_cli.tor.help_validate",
		"server_cli.tor.help_vanity_apply", "server_cli.tor.help_vanity_start", "server_cli.tor.help_vanity_stop",
		"server_cli.tor.hostname_missing", "server_cli.tor.imported_address", "server_cli.tor.issue",
		"server_cli.tor.new_address", "server_cli.tor.no_running_server", "server_cli.tor.offline_heading",
		"server_cli.tor.path_absolute", "server_cli.tor.pid", "server_cli.tor.prefix_duplicate",
		"server_cli.tor.prefix_required", "server_cli.tor.prefix_value_required", "server_cli.tor.restarted",
		"server_cli.tor.status_connected", "server_cli.tor.status_disconnected", "server_cli.tor.status_unknown",
		"server_cli.tor.torrc_missing", "server_cli.tor.unknown_option", "server_cli.tor.unknown_subcommand",
		"server_cli.tor.usage_import_keys", "server_cli.tor.usage_vanity", "server_cli.tor.usage_vanity_stop",
		"server_cli.tor.vanity_candidates", "server_cli.tor.vanity_not_running", "server_cli.tor.vanity_started",
		"server_cli.tor.vanity_state", "server_cli.tor.vanity_stopped", "server_cli.tor.version",
		"server_cli.tor.workers_duplicate", "server_cli.tor.workers_integer", "server_cli.tor.workers_minimum",
		"server_cli.tor.workers_value_required", "server_cli.tor.vanity_prefix", "server_cli.tor.vanity_workers",
		"server_cli.tor.vanity_attempts", "server_cli.tor.vanity_rate", "server_cli.tor.vanity_elapsed_seconds",
		"server_cli.tor.vanity_state_idle", "server_cli.tor.vanity_state_running", "server_cli.tor.vanity_state_found",
	}
	if len(keys) != 63 {
		t.Fatalf("Tor CLI translation inventory has %d keys, want 63", len(keys))
	}
	locales, err := fs.ReadDir(LocalesFS(), "locales")
	if err != nil {
		t.Fatalf("cannot read locales: %v", err)
	}
	for _, locale := range locales {
		if locale.IsDir() || !strings.HasSuffix(locale.Name(), ".json") {
			continue
		}
		data, err := fs.ReadFile(LocalesFS(), "locales/"+locale.Name())
		if err != nil {
			t.Errorf("%s: cannot read locale: %v", locale.Name(), err)
			continue
		}
		var raw interface{}
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Errorf("%s: cannot parse locale: %v", locale.Name(), err)
			continue
		}
		translations := make(map[string]string)
		flattenTranslations("", raw, translations)
		for _, key := range keys {
			value, ok := translations[key]
			if !ok {
				t.Errorf("%s: missing Tor CLI translation %q", locale.Name(), key)
				continue
			}
			if locale.Name() != "en.json" && value == key {
				t.Errorf("%s: Tor CLI translation %q is an untranslated key", locale.Name(), key)
			}
		}
	}
}

func TestServerCLICatalogCallsitesExistInEveryLocale(t *testing.T) {
	pattern := regexp.MustCompile(`"((?:server_cli\.(?:tor|pgp|maintenance|status|help|version|main|update|security|completions|banner)|client_cli\.shell)\.[a-zA-Z0-9_]+)"`)
	keys := make(map[string]struct{})
	for _, path := range []string{"../../app/tor_cli.go", "../../app/main_pgp.go", "../../app/maintenance_cli.go", "../../app/maintenance_backup.go", "../../app/maintenance_email.go", "../../app/maintenance_scheduler.go", "../../app/runner.go", "../../app/maintenance_security.go", "../../config/cli.go", "../../client/command/shell.go"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("cannot read server CLI source %s: %v", path, err)
		}
		for _, match := range pattern.FindAllStringSubmatch(string(data), -1) {
			keys[match[1]] = struct{}{}
		}
	}
	for _, key := range []string{
		"server_cli.banner.admin_token_once", "server_cli.banner.debug", "server_cli.banner.debugging",
		"server_cli.banner.development", "server_cli.banner.http", "server_cli.banner.https",
		"server_cli.banner.i2p_label", "server_cli.banner.listening", "server_cli.banner.listening_on",
		"server_cli.banner.mode", "server_cli.banner.production", "server_cli.banner.running_mode",
		"server_cli.banner.server_started_on", "server_cli.banner.started", "server_cli.banner.tor",
		"server_cli.banner.tor_label", "server_cli.banner.url",
		"email.security_report_status.subject", "email.security_report_status.body",
	} {
		keys[key] = struct{}{}
	}
	delete(keys, "server_cli.tor.vanity_")
	delete(keys, "server_cli.tor.vanity_state_")
	delete(keys, "server_cli.maintenance.token_status_")
	delete(keys, "server_cli.maintenance.scheduler_status_")
	for _, state := range []string{"active", "revoked", "expired"} {
		keys["server_cli.maintenance.token_status_"+state] = struct{}{}
	}
	for _, state := range []string{"unknown", "success", "failed", "skipped", "running", "interrupted"} {
		keys["server_cli.maintenance.scheduler_status_"+state] = struct{}{}
	}
	if len(keys) == 0 {
		t.Fatal("no server CLI translation keys were found; the source scan is stale")
	}
	locales, err := fs.ReadDir(LocalesFS(), "locales")
	if err != nil {
		t.Fatalf("cannot read locales: %v", err)
	}
	for _, locale := range locales {
		if locale.IsDir() || !strings.HasSuffix(locale.Name(), ".json") {
			continue
		}
		data, err := fs.ReadFile(LocalesFS(), "locales/"+locale.Name())
		if err != nil {
			t.Errorf("%s: cannot read locale: %v", locale.Name(), err)
			continue
		}
		var raw interface{}
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Errorf("%s: cannot parse locale: %v", locale.Name(), err)
			continue
		}
		translations := make(map[string]string)
		flattenTranslations("", raw, translations)
		for key := range keys {
			value, ok := translations[key]
			if !ok {
				t.Errorf("%s: missing server CLI translation %q", locale.Name(), key)
				continue
			}
			if locale.Name() != "en.json" && value == key {
				t.Errorf("%s: server CLI translation %q is an untranslated key", locale.Name(), key)
			}
		}
	}
}
