package server

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/apimgr/search/src/common/display"
	"github.com/apimgr/search/src/config"
)

type bannerWriteCounter struct {
	writes int
	bytes.Buffer
}

func (writer *bannerWriteCounter) Write(value []byte) (int, error) {
	writer.writes++
	return writer.Buffer.Write(value)
}

func TestBuildBannerInfoUsesResolvedFQDN(t *testing.T) {
	t.Setenv("DOMAIN", "search.example.com")
	cfg := config.DefaultServerConfig()
	cfg.Server.Address = "0.0.0.0"
	cfg.Server.Port = 8080

	info := BuildBannerInfo(cfg, "")
	if info.HTTPAddr != "http://search.example.com:8080" {
		t.Fatalf("HTTPAddr = %q, want resolved FQDN URL", info.HTTPAddr)
	}
	if info.ListenAddr != "search.example.com:8080" {
		t.Fatalf("ListenAddr = %q, want resolved FQDN and port", info.ListenAddr)
	}
	if strings.Contains(info.ListenAddr, cfg.Server.Address) {
		t.Fatalf("ListenAddr leaked bind address %q", info.ListenAddr)
	}
	if info.Language != cfg.Server.I18n.DefaultLanguage {
		t.Fatalf("Language = %q, want configured default %q", info.Language, cfg.Server.I18n.DefaultLanguage)
	}
}

func TestBuildBannerInfoAllowsDevelopmentTLD(t *testing.T) {
	t.Setenv("DOMAIN", "search.localhost")
	cfg := config.DefaultServerConfig()
	cfg.Server.Address = "0.0.0.0"
	cfg.Server.Port = 8080
	cfg.Server.Mode = "development"

	info := BuildBannerInfo(cfg, "")
	if info.HTTPAddr != "http://search.localhost:8080" {
		t.Fatalf("HTTPAddr = %q, want configured development hostname", info.HTTPAddr)
	}
	if info.ListenAddr != "search.localhost:8080" {
		t.Fatalf("ListenAddr = %q, want resolved FQDN and port", info.ListenAddr)
	}
}

func TestBuildBannerInfoCapturesStartupTimeAndConfiguredSMTPAddress(t *testing.T) {
	t.Setenv("TZ", "America/New_York")
	cfg := config.DefaultServerConfig()
	cfg.Server.Notifications.Email.SMTP.Host = "smtp.example.test"
	cfg.Server.Notifications.Email.SMTP.Port = 2525

	info := BuildBannerInfo(cfg, "")
	if _, err := time.Parse("January 02, 2006 at 15:04:05 MST", info.StartupDatetime); err != nil {
		t.Fatalf("StartupDatetime = %q, want human-readable startup timestamp: %v", info.StartupDatetime, err)
	}
	if info.SMTPAddress != "smtp.example.test:2525" {
		t.Fatalf("SMTPAddress = %q, want configured host:port", info.SMTPAddress)
	}
}

func TestBannerLabelsUseLocalizedCatalogKeys(t *testing.T) {
	info := &BannerInfo{Language: "en", Mode: "debug"}
	if got := bannerTextf(info, "listening_on", "url", "https://search.example.test"); got != "Listening on https://search.example.test" {
		t.Fatalf("localized listening label = %q", got)
	}
	if got := bannerTextf(info, "admin_token_once", "token", "adm_secret"); got != "Admin token (shown once): adm_secret" {
		t.Fatalf("localized one-time token label = %q", got)
	}
	if got := bannerModeText(info); got != "debug" {
		t.Fatalf("localized debug mode = %q, want debug", got)
	}
	icon, _ := bannerModeIcon(info.Mode)
	if icon != "🐛" {
		t.Fatalf("debug mode icon = %q, want 🐛", icon)
	}
}

func TestBannerDisclosesSetupTokenWithoutInteractiveTerminal(t *testing.T) {
	t.Setenv("TERM", "dumb")
	previous := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	t.Cleanup(func() { os.Stdout = previous })
	PrintBanner(&BannerInfo{AppName: "Search", Language: "en", Version: "1.0.0", Mode: "production", SetupToken: "adm_test-token"})
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = previous
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	outputText := string(output)
	if strings.Count(outputText, "Admin token (shown once): adm_test-token") != 1 {
		t.Fatalf("setup token disclosure count = %d, want 1: %s", strings.Count(outputText, "Admin token (shown once): adm_test-token"), outputText)
	}
	if !strings.HasSuffix(strings.TrimSpace(outputText), "Admin token (shown once): adm_test-token") {
		t.Fatalf("setup token was not printed on a separate line after the banner: %s", outputText)
	}
}

func TestStartupBannerUsesOneWrite(t *testing.T) {
	t.Setenv("TERM", "dumb")
	writer := &bannerWriteCounter{}
	if err := writeBanner(writer, &BannerInfo{
		AppName: "Search", Language: "en", Version: "1.0.0", Mode: "production",
		SetupToken: "adm_example",
	}); err != nil {
		t.Fatalf("writeBanner() error = %v", err)
	}
	if writer.writes != 1 {
		t.Fatalf("startup banner writes = %d, want 1", writer.writes)
	}
	if !strings.Contains(writer.String(), "Admin token (shown once): adm_example") {
		t.Fatalf("one-time token disclosure missing from single startup write: %s", writer.String())
	}
}

func TestStartupBannerOmitsTokenWhenNotGenerated(t *testing.T) {
	writer := &bannerWriteCounter{}
	if err := writeBanner(writer, &BannerInfo{
		AppName: "Search", Language: "en", Version: "1.0.0", Mode: "production",
	}); err != nil {
		t.Fatalf("writeBanner() error = %v", err)
	}
	if strings.Contains(writer.String(), "Admin token") {
		t.Fatalf("startup banner disclosed a token without a generated token: %s", writer.String())
	}
}

func TestCompactBannerIncludesI2PAddress(t *testing.T) {
	previous := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	t.Cleanup(func() { os.Stdout = previous })
	printBannerCompact(&BannerInfo{
		AppName: "Search", Language: "en", Version: "1.0.0", Mode: "production",
		I2PAddr: "http://search.b32.i2p", ListenAddr: "search.example.com:8080",
		StartupDatetime: "November 28, 2026 at 12:00:00 EST", SMTPAddress: "smtp.example.test:2525",
	})
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = previous
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), "search.b32.i2p") {
		t.Fatalf("compact banner omitted I2P address: %s", output)
	}
	if !strings.Contains(string(output), "November 28, 2026 at 12:00:00 EST") {
		t.Fatalf("compact banner omitted captured startup timestamp: %s", output)
	}
	if !strings.Contains(string(output), "SMTP: smtp.example.test:2525") {
		t.Fatalf("compact banner omitted configured SMTP endpoint: %s", output)
	}
}

func TestPlainBannerOmitsOverlayAndSMTPExtras(t *testing.T) {
	display.InitOutput("off")
	t.Cleanup(func() { display.InitOutput("auto") })
	previous := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	t.Cleanup(func() { os.Stdout = previous })
	printBannerPlain(&BannerInfo{
		AppName: "Search", Language: "en", Version: "1.0.0", Mode: "production",
		TorAddr: "http://search.onion", I2PAddr: "http://search.b32.i2p",
		SMTPAddress: "smtp.example.test:2525", StartupDatetime: "November 28, 2026 at 12:00:00 EST",
	})
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = previous
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	text := string(output)
	if strings.Contains(text, "search.onion") || strings.Contains(text, "search.b32.i2p") || strings.Contains(text, "smtp.example.test") {
		t.Fatalf("plain banner included overlay or SMTP extras: %s", text)
	}
	if strings.ContainsRune(text, '\033') {
		t.Fatalf("plain banner emitted ANSI escapes when colors are disabled: %q", text)
	}
	if !strings.Contains(text, "November 28, 2026 at 12:00:00 EST") {
		t.Fatalf("plain banner omitted its startup timestamp: %s", text)
	}
}

func TestFormatBannerTimestampUsesHumanReadableFormat(t *testing.T) {
	value := time.Date(2026, time.January, 5, 14, 3, 7, 0, time.UTC)
	if got, want := formatBannerTimestamp(value), "January 05, 2026 at 14:03:07 UTC"; got != want {
		t.Fatalf("formatBannerTimestamp() = %q, want %q", got, want)
	}
}

func TestBuildBannerInfoKeepsTorHTTPInHTTPSOnlyMode(t *testing.T) {
	t.Setenv("DOMAIN", "search.example.com")
	cfg := config.DefaultServerConfig()
	cfg.Server.Address = "0.0.0.0"
	cfg.Server.Port = 443
	cfg.Server.SSL.Enabled = true

	info := BuildBannerInfo(cfg, "https://exampleonion.onion")
	if info.TorAddr != "http://exampleonion.onion" {
		t.Fatalf("TorAddr = %q, want HTTP regardless of clearnet TLS mode", info.TorAddr)
	}
}
