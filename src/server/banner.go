package server

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/apimgr/search/src/common/display"
	localizedformat "github.com/apimgr/search/src/common/format"
	"github.com/apimgr/search/src/common/httputil"
	"github.com/apimgr/search/src/common/i18n"
	"github.com/apimgr/search/src/common/netutil"
	"github.com/apimgr/search/src/config"
	"github.com/apimgr/search/src/logging"
	"github.com/apimgr/search/src/mode"
	"golang.org/x/term"
)

var bannerOutputMu sync.Mutex
var bannerOutput io.Writer

func currentBannerOutput() io.Writer {
	if bannerOutput != nil {
		return bannerOutput
	}
	return os.Stdout
}

func bannerPrintf(format string, args ...any) {
	if _, err := fmt.Fprintf(currentBannerOutput(), format, args...); err != nil {
		slog.Debug("failed to write startup banner", "error", err)
	}
}

func bannerPrintln(args ...any) {
	if _, err := fmt.Fprintln(currentBannerOutput(), args...); err != nil {
		slog.Debug("failed to write startup banner", "error", err)
	}
}

func bannerPrint(args ...any) {
	if _, err := fmt.Fprint(currentBannerOutput(), args...); err != nil {
		slog.Debug("failed to write startup banner", "error", err)
	}
}

// color wraps text in ANSI color code if colors are enabled
// Per AI.md PART 8: NO_COLOR disables colors
func color(code, text string) string {
	if display.IsColorOutputEnabled() {
		return code + text + "\033[0m"
	}
	return text
}

// BannerInfo holds information for the startup banner
type BannerInfo struct {
	AppName         string
	Language        string
	Version         string
	Mode            string
	Debug           bool
	HTTPPort        int
	HTTPSPort       int
	HTTPAddr        string
	HTTPSAddr       string
	TorAddr         string
	I2PAddr         string
	ListenAddr      string
	SetupToken      string
	StartupDatetime string
	SMTPAddress     string
	IsHTTPS         bool
}

func bannerText(info *BannerInfo, key string, args ...interface{}) string {
	language := "en"
	if info != nil && info.Language != "" {
		language = info.Language
	}
	return i18n.T(language, "server_cli.banner."+key, args...)
}

func bannerTextf(info *BannerInfo, key string, args ...interface{}) string {
	language := "en"
	if info != nil && info.Language != "" {
		language = info.Language
	}
	return i18n.Tf(language, "server_cli.banner."+key, args...)
}

func bannerModeText(info *BannerInfo) string {
	switch strings.ToLower(info.Mode) {
	case "debug":
		return bannerText(info, "debug")
	case "development":
		return bannerText(info, "development")
	default:
		return bannerText(info, "production")
	}
}

// PrintBanner prints a responsive startup banner per AI.md PART 15 spec.
// Adapts to terminal width: ≥80 full box drawing, 60-79 compact, 40-59 minimal,
// <40 micro single-line, NO_COLOR/TERM=dumb plain text (no emojis or box drawing).
// bannerPrintln( ...) is used throughout this function: this is intentional
// terminal-only banner output, not application logging; log/slog must not be used here
// as it would prepend timestamps and log levels to visual border characters.
func PrintBanner(info *BannerInfo) {
	if err := writeBanner(os.Stdout, info); err != nil {
		slog.Debug("failed to write startup banner", "error", err)
	}
}

func writeBanner(destination io.Writer, info *BannerInfo) error {
	return writeBannerWithTokenDisclosure(destination, info, term.IsTerminal(int(os.Stdout.Fd())))
}

func writeBannerWithTokenDisclosure(destination io.Writer, info *BannerInfo, discloseSetupToken bool) error {
	bannerOutputMu.Lock()
	defer bannerOutputMu.Unlock()
	previousOutput := bannerOutput
	var output bytes.Buffer
	bannerOutput = &output
	defer func() { bannerOutput = previousOutput }()

	width := getTerminalWidth()

	// Plain mode: no emojis (NO_COLOR, TERM=dumb)
	if !display.IsColorOutputEnabled() || os.Getenv("TERM") == "dumb" {
		printBannerPlain(info)
	} else {
		switch {
		case width >= 80:
			printBannerFull(info, width)
		case width >= 60:
			printBannerCompact(info)
		case width >= 40:
			printBannerMinimal(info)
		default:
			printBannerMicro(info)
		}
	}
	if discloseSetupToken && info != nil && info.SetupToken != "" {
		bannerPrintf("%s\n", bannerTextf(info, "admin_token_once", "token", info.SetupToken))
	}
	var err error
	logging.WithConsoleOutputLock(func() {
		_, err = destination.Write(output.Bytes())
	})
	return err
}

// getTerminalWidth returns the raw terminal width (unclamped).
// Returns 80 as default when the terminal size cannot be determined.
func getTerminalWidth() int {
	width, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || width < 1 {
		return 80
	}
	return width
}

// printBannerFull renders the full box-drawing banner for terminals ≥80 columns.
// Per AI.md PART 15: Full branded banner with icons and URLs.
func printBannerFull(info *BannerInfo, width int) {
	// Cap width to avoid overly wide banners on very large terminals
	if width > 120 {
		width = 120
	}
	innerWidth := width - 4

	bannerPrintln()
	printTopBorder(width)
	printHeaderLine(info, innerWidth)
	printSeparator(width)
	printModeLine(info, innerWidth)
	printSeparator(width)
	printURLLines(info, innerWidth)
	printSeparator(width)
	printListenLine(info, innerWidth)
	printTimestampLine(info, innerWidth)
	printBannerSMTP(info)
	printBottomBorder(width)
	bannerPrintln()
}

// printBannerCompact renders the compact banner for 60-79 column terminals.
// Per AI.md PART 15: Icons + text only, no box drawing.
func printBannerCompact(info *BannerInfo) {
	appName := info.AppName
	if appName == "" {
		appName = "Search"
	}

	rocket := display.Emoji("🚀", "*")
	pkg := display.Emoji("📦", "v")
	bannerPrintf("%s %s %s%s\n",
		color("\033[1;35m", rocket+" "+strings.ToUpper(appName)),
		"",
		color("\033[33m", pkg),
		info.Version)

	modeIcon, modeColor := bannerModeIcon(info.Mode)
	bannerPrintf("%s %s\n",
		modeIcon,
		color(modeColor, bannerTextf(info, "mode", "mode", bannerModeText(info))))

	if info.HTTPSAddr != "" {
		lock := display.Emoji("🔐", "[SSL]")
		bannerPrintf("%s %s\n", lock, color("\033[32m", info.HTTPSAddr))
	}
	if info.HTTPAddr != "" && (info.HTTPSAddr == "" || info.HTTPSPort > 0) {
		globe := display.Emoji("🌐", "[WEB]")
		bannerPrintf("%s %s\n", globe, color("\033[34m", info.HTTPAddr))
	}
	if info.TorAddr != "" {
		onion := display.Emoji("🧅", "[TOR]")
		bannerPrintf("%s %s\n", onion, color("\033[35m", info.TorAddr))
	}
	if info.I2PAddr != "" {
		link := display.Emoji("🔗", "[I2P]")
		bannerPrintf("%s %s\n", link, color("\033[36m", bannerTextf(info, "i2p_address", "address", info.I2PAddr)))
	}

	proto := "http"
	if info.IsHTTPS {
		proto = "https"
	}
	listen := display.Emoji("📡", "[LISTEN]")
	bannerPrintf("%s %s\n",
		listen,
		color("\033[36m", bannerTextf(info, "listening", "url", fmt.Sprintf("%s://%s", proto, info.ListenAddr))))

	ok := display.Emoji("✅", "[OK]")
	ts := bannerStartupDatetime(info)
	bannerPrintf("%s %s\n", ok, color("\033[32m", bannerTextf(info, "started", "timestamp", ts)))
	printBannerSMTP(info)
	bannerPrintln()
}

// printBannerMinimal renders the minimal banner for 40-59 column terminals.
// Per AI.md PART 15: Abbreviated, no icons.
func printBannerMinimal(info *BannerInfo) {
	appName := info.AppName
	if appName == "" {
		appName = "Search"
	}

	bannerPrintf("%s %s\n", appName, info.Version)
	bannerPrintf("%s\n", bannerModeText(info))

	addr := info.ListenAddr
	if addr != "" {
		bannerPrintf("%s\n", addr)
	}
	bannerPrintln()
}

// printBannerMicro renders the micro banner for terminals <40 columns.
// Per AI.md PART 15: Single line only.
func printBannerMicro(info *BannerInfo) {
	appName := info.AppName
	if appName == "" {
		appName = "Search"
	}

	addr := info.ListenAddr
	if addr != "" {
		bannerPrintf("%s %s\n", appName, addr)
	} else {
		bannerPrintf("%s\n", appName)
	}
}

// printBannerPlain renders a plain text banner with no emojis or ANSI codes.
// Per AI.md PART 15: NO_COLOR / TERM=dumb output.
func printBannerPlain(info *BannerInfo) {
	appName := info.AppName
	if appName == "" {
		appName = "Search"
	}

	bannerPrintf("%s v%s\n", color("\033[1;35m", appName), color("\033[33m", info.Version))
	bannerPrintf("%s\n", color("\033[36m", bannerTextf(info, "mode", "mode", bannerModeText(info))))

	if info.HTTPSAddr != "" {
		bannerPrintf("%s\n", color("\033[32m", bannerTextf(info, "url", "url", info.HTTPSAddr)))
	}
	if info.HTTPAddr != "" && (info.HTTPSAddr == "" || info.HTTPSPort > 0) {
		bannerPrintf("%s\n", color("\033[34m", bannerTextf(info, "url", "url", info.HTTPAddr)))
	}
	proto := "http"
	if info.IsHTTPS {
		proto = "https"
	}
	if info.ListenAddr != "" {
		bannerPrintf("%s\n", color("\033[36m", bannerTextf(info, "listening", "url", fmt.Sprintf("%s://%s", proto, info.ListenAddr))))
	}
	bannerPrintf("%s\n", color("\033[32m", bannerTextf(info, "started", "timestamp", bannerStartupDatetime(info))))
	bannerPrintln()
}

func printBannerSMTP(info *BannerInfo) {
	if info != nil && info.SMTPAddress != "" {
		bannerPrintf("%s\n", bannerTextf(info, "smtp", "address", info.SMTPAddress))
	}
}

// bannerModeIcon returns the emoji/icon and ANSI color for the current mode.
func bannerModeIcon(mode string) (string, string) {
	switch strings.ToLower(mode) {
	case "production":
		return display.Emoji("🔒", "[PROD]"), "\033[32m"
	case "debug":
		return display.Emoji("🐛", "[DEBUG]"), "\033[31m"
	default:
		return display.Emoji("🔧", "[DEV]"), "\033[33m"
	}
}

// primaryURLHost returns the primary display URL (HTTPS preferred over HTTP).
func primaryURLHost(info *BannerInfo) string {
	if info.HTTPSAddr != "" {
		return info.HTTPSAddr
	}
	if info.HTTPAddr != "" {
		return info.HTTPAddr
	}
	return ""
}

// printTopBorder prints the top border
// Per AI.md PART 8: Respects NO_COLOR for border colors
// bannerPrintln() is intentional terminal banner output, not application logging
func printTopBorder(width int) {
	border := "╭" + strings.Repeat("─", width-2) + "╮"
	bannerPrintln(color("\033[36m", border))
}

// printBottomBorder prints the bottom border
// Per AI.md PART 8: Respects NO_COLOR for border colors
// bannerPrintln() is intentional terminal banner output, not application logging
func printBottomBorder(width int) {
	border := "╰" + strings.Repeat("─", width-2) + "╯"
	bannerPrintln(color("\033[36m", border))
}

// printSeparator prints a separator line
// Per AI.md PART 8: Respects NO_COLOR for border colors
// bannerPrintln() is intentional terminal banner output, not application logging
func printSeparator(width int) {
	separator := "├" + strings.Repeat("─", width-2) + "┤"
	bannerPrintln(color("\033[36m", separator))
}

// printLine prints a padded line within the banner
// Per AI.md PART 8: Respects NO_COLOR for border colors
// fmt.Fprint/Fprintln(os.Stdout) is intentional terminal banner output, not application logging
func printLine(content string, innerWidth int) {
	border := color("\033[36m", "│")
	bannerPrint(border + "  ")
	visibleLen := visibleLength(content)
	padding := innerWidth - visibleLen
	if padding < 0 {
		padding = 0
	}
	bannerPrint(content)
	bannerPrint(strings.Repeat(" ", padding))
	bannerPrintln(border)
}

// visibleLength calculates the visible length of a string (ignoring ANSI escape codes)
func visibleLength(s string) int {
	length := 0
	inEscape := false
	for _, r := range s {
		if r == '\033' {
			inEscape = true
			continue
		}
		if inEscape {
			if r == 'm' {
				inEscape = false
			}
			continue
		}
		length++
	}
	return length
}

// printHeaderLine prints the app name and version
// Per AI.md PART 8: Uses display.Emoji() for NO_COLOR fallback
func printHeaderLine(info *BannerInfo, innerWidth int) {
	appName := info.AppName
	if appName == "" {
		appName = "Search"
	}

	rocket := display.Emoji("🚀", "[*]")
	pkg := display.Emoji("📦", "v")
	header := fmt.Sprintf("%s %s · %s%s",
		color("\033[1;35m", rocket+" "+strings.ToUpper(appName)),
		"",
		color("\033[33m", pkg),
		info.Version)
	printLine(header, innerWidth)
}

// printModeLine prints the mode and debug status
// Per AI.md PART 8: Uses display.Emoji() for NO_COLOR fallback
func printModeLine(info *BannerInfo, innerWidth int) {
	modeIcon, modeColor := bannerModeIcon(info.Mode)
	modeLine := fmt.Sprintf("%s %s", modeIcon, color(modeColor, bannerTextf(info, "running_mode", "mode", bannerModeText(info))))

	if info.Debug {
		modeLine += " [" + color("\033[35m", bannerText(info, "debugging")) + "]"
	}

	printLine(modeLine, innerWidth)
}

// printURLLines prints the access URLs
// Per AI.md PART 8: Uses display.Emoji() for NO_COLOR fallback
func printURLLines(info *BannerInfo, innerWidth int) {
	// Tor URL (if available)
	if info.TorAddr != "" {
		torIcon := display.Emoji("🧅", "[TOR]")
		torLine := fmt.Sprintf("%s %s  %s", torIcon, color("\033[35m", bannerText(info, "tor_label")), info.TorAddr)
		printLine(torLine, innerWidth)
	}

	// I2P URL (if available)
	if info.I2PAddr != "" {
		i2pIcon := display.Emoji("🔗", "[I2P]")
		i2pLine := fmt.Sprintf("%s %s  %s", i2pIcon, color("\033[36m", bannerText(info, "i2p_label")), info.I2PAddr)
		printLine(i2pLine, innerWidth)
	}

	// HTTPS URL
	if info.HTTPSAddr != "" {
		httpsIcon := display.Emoji("🔐", "[SSL]")
		httpsLine := fmt.Sprintf("%s %s  %s", httpsIcon, color("\033[32m", bannerText(info, "https")), info.HTTPSAddr)
		printLine(httpsLine, innerWidth)
	}

	// HTTP URL (only show if no HTTPS or in dual port mode)
	if info.HTTPAddr != "" && (info.HTTPSAddr == "" || info.HTTPSPort > 0) {
		httpIcon := display.Emoji("🌐", "[WEB]")
		httpLine := fmt.Sprintf("%s %s   %s", httpIcon, color("\033[34m", bannerText(info, "http")), info.HTTPAddr)
		printLine(httpLine, innerWidth)
	}
}

// printListenLine prints the listening address
// Per AI.md PART 8: Uses display.Emoji() for NO_COLOR fallback
func printListenLine(info *BannerInfo, innerWidth int) {
	if info.ListenAddr == "" {
		return
	}
	proto := "http"
	if info.IsHTTPS {
		proto = "https"
	}
	listenIcon := display.Emoji("📡", "[LISTEN]")
	listenLine := fmt.Sprintf("%s %s", listenIcon, color("\033[36m", bannerTextf(info, "listening_on", "url", fmt.Sprintf("%s://%s", proto, info.ListenAddr))))
	printLine(listenLine, innerWidth)
}

// printTimestampLine prints the startup timestamp
// Per AI.md PART 8: Uses display.Emoji() for NO_COLOR fallback
func printTimestampLine(info *BannerInfo, innerWidth int) {
	// Format: January 15, 2025 at 09:00:00 EST
	timestamp := bannerStartupDatetime(info)
	okIcon := display.Emoji("✅", "[OK]")
	timeLine := fmt.Sprintf("%s %s", okIcon, color("\033[32m", bannerTextf(info, "server_started_on", "timestamp", timestamp)))
	printLine(timeLine, innerWidth)
}

func formatBannerTimestamp(value time.Time) string {
	return localizedformat.FormatTimeInZone(value, "en", value.Location())
}

func bannerStartupDatetime(info *BannerInfo) string {
	if info != nil && info.StartupDatetime != "" {
		return info.StartupDatetime
	}
	zone := strings.TrimSpace(os.Getenv("TZ"))
	if zone == "" {
		zone = "America/New_York"
	}
	location := time.Local
	if location == nil {
		location = time.UTC
	}
	if loaded, err := time.LoadLocation(zone); err == nil {
		location = loaded
	} else if loaded, fallbackErr := time.LoadLocation("America/New_York"); fallbackErr == nil {
		location = loaded
	}
	language := "en"
	if info != nil && info.Language != "" {
		language = info.Language
	}
	return localizedformat.FormatTimeInZone(time.Now(), language, location)
}

// BuildBannerInfo creates banner info from server configuration
func BuildBannerInfo(cfg *config.ServerConfig, torAddr string) *BannerInfo {
	info := &BannerInfo{
		AppName:  "Search",
		Language: cfg.Server.I18n.DefaultLanguage,
		Version:  config.Version,
		Mode:     cfg.Server.Mode,
		Debug:    mode.IsDebugEnabled(),
	}
	info.StartupDatetime = bannerStartupDatetime(info)
	if smtp := cfg.Server.Notifications.Email.SMTP; strings.TrimSpace(smtp.Host) != "" {
		info.SMTPAddress = net.JoinHostPort(smtp.Host, strconv.Itoa(smtp.Port))
	}

	// Determine ports and addresses
	port := cfg.Server.GetHTTPPort()
	httpsPort := cfg.Server.HTTPSPort
	httputil.ConfigureStartupURLResolverForPorts(cfg, port, httpsPort)

	// Resolve a public host independently of the bind address and server.fqdn.
	host := getDisplayHost(cfg)

	// Single port mode
	if httpsPort == 0 {
		if cfg.Server.SSL.Enabled || port == 443 {
			info.HTTPSAddr = startupListenerDisplayURL(true)
			info.HTTPSPort = port
			info.IsHTTPS = true
		} else {
			info.HTTPAddr = startupListenerDisplayURL(false)
			info.HTTPPort = port
		}
		info.ListenAddr = resolvedListenAddress(host, port)
	} else {
		// Dual port mode
		info.HTTPAddr = startupListenerDisplayURL(false)
		info.HTTPSAddr = startupListenerDisplayURL(true)
		info.HTTPPort = port
		info.HTTPSPort = httpsPort
		info.IsHTTPS = true
		info.ListenAddr = resolvedListenAddress(host, port)
	}

	// Overlay addresses always use HTTP; clearnet HTTPS-only mode never
	// propagates to Tor because the onion address is the network identity.
	if torAddr != "" {
		info.TorAddr = "http://" + strings.TrimPrefix(strings.TrimPrefix(torAddr, "http://"), "https://")
	}

	return info
}

func startupListenerDisplayURL(https bool) string {
	value, ok := httputil.BuildStartupURLForListener("", https)
	if !ok {
		return ""
	}
	return strings.TrimSuffix(value, "/")
}

// getDisplayHost returns the best hostname for display
func getDisplayHost(cfg *config.ServerConfig) string {
	if cfg == nil {
		return ""
	}
	resolvedURL, ok := httputil.BuildStartupURL("")
	if !ok {
		return ""
	}
	parsed, err := url.Parse(resolvedURL)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

func resolvedListenAddress(host string, port int) string {
	if strings.TrimSpace(host) == "" {
		return ""
	}
	if port == 80 || port == 443 {
		return bracketIPv6(host)
	}
	return netutil.JoinHostPort(host, strconv.Itoa(port))
}

func bracketIPv6(host string) string {
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		return "[" + host + "]"
	}
	return host
}
