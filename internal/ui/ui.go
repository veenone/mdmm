// Package ui provides user interface utilities including colored output, progress reporting,
// and formatted display functions for the MSBuild Manager tool.
package ui

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"msbuild-manager/internal/utils"
)

// Color codes for terminal output
const (
	ColorReset   = "\033[0m"
	ColorRed     = "\033[31m"
	ColorGreen   = "\033[32m"
	ColorYellow  = "\033[33m"
	ColorBlue    = "\033[34m"
	ColorPurple  = "\033[35m"
	ColorMagenta = "\033[35m"
	ColorCyan    = "\033[36m"
	ColorWhite   = "\033[37m"
	ColorBold    = "\033[1m"
	ColorDim     = "\033[2m"
)

// UI provides colored and formatted output functionality.
type UI struct {
	EnableColors bool
}

// NewUI creates a new UI instance with color detection.
func NewUI() *UI {
	return &UI{
		EnableColors: supportsColor(),
	}
}

// supportsColor detects if the terminal supports ANSI colors.
func supportsColor() bool {
	// Check for common environment variables that indicate color support
	term := os.Getenv("TERM")
	colorTerm := os.Getenv("COLORTERM")

	// Windows Terminal, VS Code, and most modern terminals support colors
	if strings.Contains(term, "color") || colorTerm != "" ||
		os.Getenv("WT_SESSION") != "" || os.Getenv("VSCODE_PID") != "" {
		return true
	}

	// Common terminals that support colors
	supportedTerms := []string{"xterm", "screen", "tmux", "rxvt"}
	for _, supportedTerm := range supportedTerms {
		if strings.Contains(term, supportedTerm) {
			return true
		}
	}

	return runtime.GOOS != "windows" // Assume Unix-like systems support colors
}

// Colorize adds color to text if colors are enabled.
func (ui *UI) Colorize(color, text string) string {
	if !ui.EnableColors {
		return text
	}
	return color + text + ColorReset
}

// Success prints a success message in green.
func (ui *UI) Success(format string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Printf("%s✓ %s%s\n", ui.Colorize(ColorGreen, ""), message, ColorReset)
}

// Error prints an error message in red.
func (ui *UI) Error(format string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Printf("%s✗ %s%s\n", ui.Colorize(ColorRed, ""), message, ColorReset)
}

// Warning prints a warning message in yellow.
func (ui *UI) Warning(format string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Printf("%s⚠ %s%s\n", ui.Colorize(ColorYellow, ""), message, ColorReset)
}

// Info prints an info message in blue.
func (ui *UI) Info(format string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Printf("%sℹ %s%s\n", ui.Colorize(ColorBlue, ""), message, ColorReset)
}

// Progress prints a progress message in cyan.
func (ui *UI) Progress(format string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Printf("%s⟳ %s%s\n", ui.Colorize(ColorCyan, ""), message, ColorReset)
}

// Header prints a styled header.
func (ui *UI) Header(title string) {
	border := strings.Repeat("=", len(title)+4)
	fmt.Printf("\n%s\n= %s =\n%s\n\n", ui.Colorize(ColorBold, border), 
		ui.Colorize(ColorBold, title), ui.Colorize(ColorBold, border))
}

// Section prints a styled section title.
func (ui *UI) Section(title string) {
	fmt.Printf("\n%s%s%s\n", ui.Colorize(ColorBold+ColorCyan, ""), title, ColorReset)
}

// Bullet prints a bullet point.
func (ui *UI) Bullet(format string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Printf("  %s• %s%s\n", ui.Colorize(ColorCyan, ""), message, ColorReset)
}

// TableRow prints a table row with columns.
func (ui *UI) TableRow(columns ...string) {
	paddedColumns := make([]string, len(columns))
	for i, col := range columns {
		paddedColumns[i] = fmt.Sprintf("%-20s", col)
	}
	fmt.Printf("  %s\n", strings.Join(paddedColumns, " | "))
}

// TableHeader prints a table header with columns.
func (ui *UI) TableHeader(columns ...string) {
	// Calculate total width for the header
	totalWidth := len(columns)*22 + (len(columns)-1)*3 - 2 // 22 per column (20 + padding), 3 for " | ", -2 for edges

	// Print top border
	fmt.Printf("  %s%s%s\n", ui.Colorize(ColorCyan, "┌"), 
		ui.Colorize(ColorCyan, strings.Repeat("─", totalWidth)), 
		ui.Colorize(ColorCyan, "┐"))

	// Print header row with bold styling
	paddedColumns := make([]string, len(columns))
	for i, col := range columns {
		paddedColumns[i] = fmt.Sprintf("%-20s", ui.Colorize(ColorBold, col))
	}
	fmt.Printf("  %s %s %s\n", ui.Colorize(ColorCyan, "│"), 
		strings.Join(paddedColumns, ui.Colorize(ColorCyan, " │ ")),
		ui.Colorize(ColorCyan, "│"))

	// Print separator
	fmt.Printf("  %s%s%s\n", ui.Colorize(ColorCyan, "├"), 
		ui.Colorize(ColorCyan, strings.Repeat("─", totalWidth)),
		ui.Colorize(ColorCyan, "┤"))
}

// TableRowColored prints a colored table row.
func (ui *UI) TableRowColored(columns []string, colors []string) {
	paddedColumns := make([]string, len(columns))
	for i, col := range columns {
		color := ""
		if i < len(colors) {
			color = colors[i]
		}
		paddedColumns[i] = fmt.Sprintf("%-20s", ui.Colorize(color, col))
	}
	fmt.Printf("  %s %s %s\n", ui.Colorize(ColorCyan, "│"), 
		strings.Join(paddedColumns, ui.Colorize(ColorCyan, " │ ")),
		ui.Colorize(ColorCyan, "│"))
}

// VersionTable displays a formatted table of versions with categorization.
func (ui *UI) VersionTable(title string, toolType string, versions []string) {
	ui.Section(title)
	
	if len(versions) == 0 {
		ui.Warning("No versions found")
		return
	}

	// Sort versions using our custom version sorting
	sortedVersions := utils.SortVersions(versions)
	
	ui.TableHeader("Version", "Type", "Status", "Recommendation")

	for _, version := range sortedVersions {
		versionType := ui.categorizeVersion(toolType, version)
		status := ui.getVersionStatus(version)
		recommendation := getRecommendation(toolType, version)
		
		colors := []string{
			ui.getVersionColor(version),
			ui.getTypeColor(versionType),
			ui.getStatusColor(status),
			getRecommendationColor(recommendation),
		}
		
		ui.TableRowColored([]string{version, versionType, status, recommendation}, colors)
	}

	// Print bottom border
	totalWidth := 4*22 + 3*3 - 2 // 4 columns * 22 width + 3 separators * 3 chars - 2 edge chars
	fmt.Printf("  %s%s%s\n", ui.Colorize(ColorCyan, "└"), 
		ui.Colorize(ColorCyan, strings.Repeat("─", totalWidth)),
		ui.Colorize(ColorCyan, "┘"))

	ui.Success("Found %d versions", len(sortedVersions))
}

// categorizeVersion categorizes a version based on tool type and version pattern.
func (ui *UI) categorizeVersion(toolType string, version string) string {
	switch toolType {
	case "MSBuild":
		if strings.HasPrefix(version, "17.") {
			return "VS 2022"
		} else if strings.HasPrefix(version, "16.") {
			return "VS 2019"
		} else if strings.HasPrefix(version, "15.") {
			return "VS 2017"
		} else if strings.HasPrefix(version, "14.") {
			return "VS 2015"
		}
		return "Legacy"

	case ".NET Framework":
		if strings.HasPrefix(version, "4.8") {
			return "Latest"
		} else if strings.HasPrefix(version, "4.7") || strings.HasPrefix(version, "4.6") {
			return "Modern"
		} else if strings.HasPrefix(version, "4.5") || strings.HasPrefix(version, "4.0") {
			return "Legacy"
		}
		return "Classic"

	case "Modern .NET":
		if strings.HasPrefix(version, "9.") {
			return "Current"
		} else if strings.HasPrefix(version, "8.") {
			return "LTS"
		} else if strings.HasPrefix(version, "7.") {
			return "STS"
		} else if strings.HasPrefix(version, "6.") {
			return "LTS"
		} else if strings.HasPrefix(version, "5.") {
			return "EOL"
		}
		return "Legacy"
	}

	return "Standard"
}

// getVersionColor returns the color for a version based on its characteristics.
func (ui *UI) getVersionColor(version string) string {
	// Latest/newest versions in green
	if strings.HasPrefix(version, "9.") || strings.HasPrefix(version, "8.") ||
		strings.HasPrefix(version, "17.") || strings.HasPrefix(version, "4.8") {
		return ColorGreen
	}
	
	// Stable/LTS versions in blue
	if strings.HasPrefix(version, "6.") || strings.HasPrefix(version, "16.") ||
		strings.HasPrefix(version, "4.7") {
		return ColorBlue
	}
	
	// Older but supported versions in yellow
	if strings.HasPrefix(version, "7.") || strings.HasPrefix(version, "15.") ||
		strings.HasPrefix(version, "4.6") {
		return ColorYellow
	}
	
	// Very old/legacy versions in red
	return ColorRed
}

// getTypeColor returns the color for version type.
func (ui *UI) getTypeColor(versionType string) string {
	switch versionType {
	case "Current", "Latest", "VS 2022":
		return ColorGreen
	case "LTS", "Modern", "VS 2019":
		return ColorBlue
	case "STS", "VS 2017":
		return ColorYellow
	case "EOL", "Legacy", "Classic", "VS 2015":
		return ColorRed
	default:
		return ColorWhite
	}
}

// getVersionStatus determines the status of a version.
func (ui *UI) getVersionStatus(version string) string {
	// This is a simplified status determination
	// In a real implementation, you might check against official EOL dates
	if strings.HasPrefix(version, "9.") || strings.HasPrefix(version, "8.") {
		return "Supported"
	} else if strings.HasPrefix(version, "7.") || strings.HasPrefix(version, "6.") {
		return "Maintained"
	} else if strings.HasPrefix(version, "5.") {
		return "EOL"
	}
	return "Legacy"
}

// getStatusColor returns the color for version status.
func (ui *UI) getStatusColor(status string) string {
	switch status {
	case "Supported":
		return ColorGreen
	case "Maintained":
		return ColorBlue
	case "EOL":
		return ColorRed
	case "Legacy":
		return ColorYellow
	default:
		return ColorWhite
	}
}

// NewSpinner creates a new spinner for long-running operations.
func (ui *UI) NewSpinner(message string) *Spinner {
	return &Spinner{
		ui:      ui,
		message: message,
		chars:   []string{"♛", "♙", "♹", "♸", "♼", "♴", "♦", "♧", "♇", "♏"},
		active:  false,
	}
}

// Spinner represents a console spinner for indicating progress.
type Spinner struct {
	ui      *UI
	message string
	chars   []string
	active  bool
	stop    chan bool
}

// Start begins the spinner animation.
func (s *Spinner) Start() {
	s.active = true
	s.stop = make(chan bool)
	
	go func() {
		i := 0
		for {
			select {
			case <-s.stop:
				fmt.Printf("\r%s\r", strings.Repeat(" ", len(s.message)+10))
				return
			default:
				fmt.Printf("\r%s %s", s.ui.Colorize(ColorCyan, s.chars[i%len(s.chars)]), s.message)
				time.Sleep(100 * time.Millisecond)
				i++
			}
		}
	}()
}

// Stop ends the spinner animation.
func (s *Spinner) Stop() {
	if s.active {
		s.active = false
		s.stop <- true
		close(s.stop)
	}
}

// getRecommendation provides a recommendation for a tool version.
func getRecommendation(toolType string, version string) string {
	switch toolType {
	case "MSBuild":
		if strings.HasPrefix(version, "17.") {
			return "Recommended"
		} else if strings.HasPrefix(version, "16.") {
			return "Stable"
		}
		return "Consider Upgrade"

	case ".NET Framework":
		if version == "4.8.1" || version == "4.8" {
			return "Latest"
		} else if strings.HasPrefix(version, "4.7") {
			return "Good Choice"
		}
		return "Consider Upgrade"

	case "Modern .NET":
		if strings.HasPrefix(version, "8.") {
			return "LTS Recommended"
		} else if strings.HasPrefix(version, "9.") {
			return "Latest"
		} else if strings.HasPrefix(version, "6.") {
			return "LTS Stable"
		}
		return "Consider Upgrade"
	}

	return "Standard"
}

// getRecommendationColor returns the color for recommendation text.
func getRecommendationColor(recommendation string) string {
	switch recommendation {
	case "Recommended", "Latest", "LTS Recommended":
		return ColorGreen
	case "Stable", "Good Choice", "LTS Stable":
		return ColorBlue
	case "Standard":
		return ColorWhite
	case "Consider Upgrade":
		return ColorYellow
	default:
		return ColorWhite
	}
}

// Enhanced error handling and user feedback methods

// ErrorWithSuggestion prints an error with a helpful suggestion.
func (ui *UI) ErrorWithSuggestion(format string, suggestion string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Printf("%s✗ %s%s\n", ui.Colorize(ColorRed, ""), message, ColorReset)
	if suggestion != "" {
		fmt.Printf("%s💡 Suggestion: %s%s\n", ui.Colorize(ColorYellow, ""), suggestion, ColorReset)
	}
}

// WarningWithAction prints a warning with a suggested action.
func (ui *UI) WarningWithAction(message, action string) {
	fmt.Printf("%s⚠ %s%s\n", ui.Colorize(ColorYellow, ""), message, ColorReset)
	if action != "" {
		fmt.Printf("%s🔧 Try: %s%s\n", ui.Colorize(ColorBlue, ""), action, ColorReset)
	}
}

// ProgressWithETA prints progress with estimated time remaining.
func (ui *UI) ProgressWithETA(format string, eta string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Printf("%s⟳ %s", ui.Colorize(ColorCyan, ""), message)
	if eta != "" {
		fmt.Printf(" %s(ETA: %s)%s", ui.Colorize(ColorDim, ""), eta, ColorReset)
	}
	fmt.Println()
}

// InfoBox prints an information box with borders.
func (ui *UI) InfoBox(title string, items []string) {
	titleLen := len(title)
	maxItemLen := 0
	for _, item := range items {
		if len(item) > maxItemLen {
			maxItemLen = len(item)
		}
	}
	
	width := maxItemLen
	if titleLen > width {
		width = titleLen
	}
	width += 4 // Add padding

	// Top border
	fmt.Printf("  %s%s%s\n", ui.Colorize(ColorCyan, "┌"), 
		ui.Colorize(ColorCyan, strings.Repeat("─", width)), 
		ui.Colorize(ColorCyan, "┐"))

	// Title
	padding := width - titleLen
	leftPad := padding / 2
	rightPad := padding - leftPad
	fmt.Printf("  %s %s%s%s %s\n", ui.Colorize(ColorCyan, "│"), 
		strings.Repeat(" ", leftPad),
		ui.Colorize(ColorBold, title),
		strings.Repeat(" ", rightPad),
		ui.Colorize(ColorCyan, "│"))

	// Separator
	fmt.Printf("  %s%s%s\n", ui.Colorize(ColorCyan, "├"), 
		ui.Colorize(ColorCyan, strings.Repeat("─", width)),
		ui.Colorize(ColorCyan, "┤"))

	// Items
	for _, item := range items {
		itemPadding := width - len(item)
		fmt.Printf("  %s %s%s %s\n", ui.Colorize(ColorCyan, "│"), 
			item,
			strings.Repeat(" ", itemPadding),
			ui.Colorize(ColorCyan, "│"))
	}

	// Bottom border
	fmt.Printf("  %s%s%s\n", ui.Colorize(ColorCyan, "└"), 
		ui.Colorize(ColorCyan, strings.Repeat("─", width)), 
		ui.Colorize(ColorCyan, "┘"))
}

// StatusIndicator prints a status with colored indicator.
func (ui *UI) StatusIndicator(status, message string, isGood bool) {
	color := ColorRed
	indicator := "✗"
	if isGood {
		color = ColorGreen
		indicator = "✓"
	}
	
	fmt.Printf("  %s%s %s: %s%s\n", ui.Colorize(color, indicator), ColorReset, status, message, ColorReset)
}

// CommandSuggestion prints a suggested command to run.
func (ui *UI) CommandSuggestion(description, command string) {
	fmt.Printf("%s💡 %s:%s\n", ui.Colorize(ColorBlue, ""), description, ColorReset)
	fmt.Printf("   %s%s%s\n", ui.Colorize(ColorBold, command), ColorReset, "")
}

// QuickHelp prints quick help information.
func (ui *UI) QuickHelp(commands []string) {
	if len(commands) == 0 {
		return
	}

	ui.Section("Quick Help")
	for _, cmd := range commands {
		ui.Bullet(cmd)
	}
}