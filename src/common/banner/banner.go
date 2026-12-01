// Package banner provides responsive startup banner printing
// Per AI.md PART 7: BINARY REQUIREMENTS - Common Go Modules
package banner

import (
	"fmt"
	"strings"

	"github.com/apimgr/search/src/common/display"
	"github.com/apimgr/search/src/common/terminal"
)

// Per AI.md PART 14 console output format
const boxWidth = 72

// BannerConfig holds banner configuration
type BannerConfig struct {
	AppName string
	Version string
	// production/development
	Mode  string
	Debug bool
	// Listen URLs
	URLs []string
	// ShowSetup is true only when the operator token was just created.
	ShowSetup   bool
	SetupToken  string
	Description string
	// SMTP status (e.g., "Auto-detected (localhost:25)")
	SMTPStatus string
}

// Print prints the banner based on terminal size
// Per AI.md PART 7 and PART 14: Console Output (First Run)
func PrintStartupBanner(bannerConfig BannerConfig) {
	size := terminal.GetSize()
	printWithSize(bannerConfig, size.Mode)
}

// printWithSize prints the banner for the given size terminalSizeMode (internal, testable)
func printWithSize(bannerConfig BannerConfig, terminalSizeMode terminal.SizeMode) {
	switch {
	case terminalSizeMode >= terminal.SizeModeStandard:
		printFull(bannerConfig)
	case terminalSizeMode >= terminal.SizeModeCompact:
		printCompact(bannerConfig)
	case terminalSizeMode >= terminal.SizeModeMinimal:
		printMinimal(bannerConfig)
	default:
		printMicro(bannerConfig)
	}
}

// printFull prints full boxed banner per AI.md PART 14
func printFull(bannerConfig BannerConfig) {
	// Box characters come from the shared symbol set so terminals without
	// Unicode support (TERM=dumb, non-UTF-8 locale) get the ASCII fallback
	// per AI.md PART 7 and PART 32.
	sym := terminal.GetSymbols()
	topLeft := sym.BoxTopLeft
	topRight := sym.BoxTopRight
	bottomLeft := sym.BoxBottomLeft
	bottomRight := sym.BoxBottomRight
	horizontal := sym.BoxHorizontal
	vertical := sym.BoxVertical
	midLeft := sym.BoxTopLeft
	midRight := sym.BoxTopRight

	hLine := strings.Repeat(horizontal, boxWidth-2)

	// Top border
	fmt.Println(topLeft + hLine + topRight)

	// Empty line
	printBoxLine(vertical, "", boxWidth)

	// App name and version
	title := fmt.Sprintf("%s %s", strings.ToUpper(bannerConfig.AppName), bannerConfig.Version)
	printBoxLine(vertical, "   "+title, boxWidth)

	// Empty line
	printBoxLine(vertical, "", boxWidth)

	// Status line
	status := "Status: Running"
	if bannerConfig.ShowSetup {
		status = "Status: Running (first run - setup available)"
	}
	printBoxLine(vertical, "   "+status, boxWidth)

	// Empty line
	printBoxLine(vertical, "", boxWidth)

	// Mid separator
	fmt.Println(midLeft + hLine + midRight)

	// Empty line
	printBoxLine(vertical, "", boxWidth)

	// Web Interface URLs
	if len(bannerConfig.URLs) > 0 {
		printBoxLine(vertical, "   "+display.Emoji("🌐", "[WEB]")+" Web Interface:", boxWidth)
		for _, url := range bannerConfig.URLs {
			printBoxLine(vertical, "      "+url, boxWidth)
		}
		printBoxLine(vertical, "", boxWidth)
	}

	// SMTP Status
	if bannerConfig.SMTPStatus != "" {
		printBoxLine(vertical, "   "+display.Emoji("📧", "[MAIL]")+" SMTP: "+bannerConfig.SMTPStatus, boxWidth)
		printBoxLine(vertical, "", boxWidth)
	}

	// Warning for first run
	if bannerConfig.ShowSetup {
		printBoxLine(vertical, "   "+display.Emoji("⚠️", "[!]")+"  Save this operator token now:", boxWidth)
		printBoxLine(vertical, "      "+bannerConfig.SetupToken, boxWidth)
		printBoxLine(vertical, "", boxWidth)
	}

	// Bottom border
	fmt.Println(bottomLeft + hLine + bottomRight)
	fmt.Println()
}

// printBoxLine prints a line within the box with padding
func printBoxLine(border, content string, width int) {
	// Calculate padding: width - 2 borders - content length
	contentLen := len(content)
	// Account for emoji width (emojis are typically 2 chars wide but take 1 rune)
	// Simple approach: just pad to fill
	padding := width - 2 - contentLen
	if padding < 0 {
		padding = 0
		content = content[:width-2]
	}
	fmt.Printf("%s%s%s%s\n", border, content, strings.Repeat(" ", padding), border)
}

// printCompact prints compact banner (60-79 cols)
// Per AI.md PART 8: Uses display.Emoji() for NO_COLOR fallback
func printCompact(bannerConfig BannerConfig) {
	fmt.Println()
	fmt.Printf("%s %s v%s\n", display.Emoji("🚀", "[*]"), bannerConfig.AppName, bannerConfig.Version)

	if bannerConfig.Mode != "" {
		var icon string
		if bannerConfig.Mode == "development" {
			icon = display.Emoji("🔧", "[DEV]")
		} else {
			icon = display.Emoji("🔒", "[PROD]")
		}
		fmt.Printf("%s Running in terminalSizeMode: %s\n", icon, bannerConfig.Mode)
	}

	for _, url := range bannerConfig.URLs {
		fmt.Printf("%s %s\n", display.Emoji("🌐", "[WEB]"), url)
	}

	if bannerConfig.ShowSetup {
		fmt.Printf("%s Save this operator token now: %s\n", display.Emoji("⚠️", "[!]"), bannerConfig.SetupToken)
	}
	fmt.Println()
}

// printMinimal prints minimal banner (40-59 cols)
func printMinimal(bannerConfig BannerConfig) {
	fmt.Printf("%s %s\n", bannerConfig.AppName, bannerConfig.Version)
	if len(bannerConfig.URLs) > 0 {
		// Extract just host:port
		fmt.Println(extractHostPort(bannerConfig.URLs[0]))
	}
	if bannerConfig.ShowSetup {
		fmt.Printf("Save this operator token now: %s\n", bannerConfig.SetupToken)
	}
}

// printMicro prints micro banner (<40 cols)
func printMicro(bannerConfig BannerConfig) {
	if len(bannerConfig.URLs) > 0 {
		fmt.Printf("%s %s\n", bannerConfig.AppName, extractHostPort(bannerConfig.URLs[0]))
	} else {
		fmt.Println(bannerConfig.AppName)
	}
	if bannerConfig.ShowSetup {
		fmt.Printf("Save operator token: %s\n", bannerConfig.SetupToken)
	}
}

// extractHostPort extracts host:port from URL
func extractHostPort(url string) string {
	// Remove protocol
	url = strings.TrimPrefix(url, "http://")
	url = strings.TrimPrefix(url, "https://")
	// Remove path
	if idx := strings.Index(url, "/"); idx != -1 {
		url = url[:idx]
	}
	return url
}

// PrintShutdown prints shutdown message
func PrintShutdown(appName string) {
	fmt.Printf("\n[INFO] %s shutting down...\n", appName)
}

// PrintError prints error message
func PrintError(err error) {
	fmt.Printf("[ERROR] %v\n", err)
}

// PrintSuccess prints success message
func PrintSuccess(msg string) {
	fmt.Printf("[INFO] %s\n", msg)
}

// PrintWarning prints warning message
func PrintWarning(msg string) {
	fmt.Printf("[WARN] %s\n", msg)
}

// PrintInfo prints info message
func PrintInfo(msg string) {
	fmt.Printf("[INFO] %s\n", msg)
}
