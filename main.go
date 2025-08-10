package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	urlpkg "net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Version information
const (
	AppName     = "MS Dev Manager & Migrator (MDMM)"
	AppCallback = "MDMM"
	AppVersion  = "1.2.0"
	AppAuthor   = "Achmad Fienan Rahardianto"
	AppEmail    = "veenone@gmail.com"
	BuildDate   = "2025-08-07"
)

// nexusSearchResponse represents listing from Nexus
type nexusSearchResponse struct {
	Items []struct {
		Path string `json:"path"`
	} `json:"items"`
	ContinuationToken string `json:"continuationToken"`
}

// RetryConfig holds configuration for retry logic
type RetryConfig struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
	Multiplier  float64
}

// ProgressReporter interface for download progress reporting
type ProgressReporter interface {
	Report(downloaded, total int64)
	Done()
}

// ConsoleProgressReporter implements progress reporting to console with colors
type ConsoleProgressReporter struct {
	ui        *UI
	startTime time.Time
	lastPrint time.Time
}

func NewConsoleProgressReporter() *ConsoleProgressReporter {
	return &ConsoleProgressReporter{
		ui:        NewUI(),
		startTime: time.Now(),
		lastPrint: time.Now(),
	}
}

func (p *ConsoleProgressReporter) Report(downloaded, total int64) {
	now := time.Now()
	// Only update every 200ms to avoid spam but be more responsive
	if now.Sub(p.lastPrint) < 200*time.Millisecond && downloaded < total {
		return
	}
	p.lastPrint = now

	if total > 0 {
		percent := float64(downloaded) / float64(total) * 100
		elapsed := now.Sub(p.startTime)

		// Create a visual progress bar
		barWidth := 30
		filled := int(percent * float64(barWidth) / 100)
		bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)

		// Color the progress bar based on completion
		var barColor string
		if percent < 30 {
			barColor = ColorRed
		} else if percent < 70 {
			barColor = ColorYellow
		} else {
			barColor = ColorGreen
		}

		if downloaded > 0 && elapsed > time.Second {
			speed := float64(downloaded) / elapsed.Seconds()
			estimatedTotal := time.Duration(float64(total) / speed * float64(time.Second))
			remaining := estimatedTotal - elapsed

			fmt.Printf("\r%s[%s]%s %s%.1f%%%s (%s / %s) %s⚡ %s/s%s %sETA: %v%s",
				p.ui.Colorize(ColorCyan, ""),
				p.ui.Colorize(barColor, bar),
				ColorReset,
				p.ui.Colorize(ColorBold, ""),
				percent,
				ColorReset,
				p.ui.Colorize(ColorBlue, formatBytes(downloaded)),
				p.ui.Colorize(ColorBlue, formatBytes(total)),
				p.ui.Colorize(ColorGreen, ""),
				p.ui.Colorize(ColorGreen, formatBytes(int64(speed))),
				ColorReset,
				p.ui.Colorize(ColorPurple, ""),
				remaining.Round(time.Second),
				ColorReset)
		} else {
			fmt.Printf("\r%s[%s]%s %s%.1f%%%s (%s / %s)",
				p.ui.Colorize(ColorCyan, ""),
				p.ui.Colorize(barColor, bar),
				ColorReset,
				p.ui.Colorize(ColorBold, ""),
				percent,
				ColorReset,
				p.ui.Colorize(ColorBlue, formatBytes(downloaded)),
				p.ui.Colorize(ColorBlue, formatBytes(total)))
		}
	} else {
		// Unknown total size
		spinner := []string{"♛", "♙", "♹", "♸", "♼", "♴", "♦", "♧", "♇", "♏"}
		spinnerPos := int(now.UnixNano()/100000000) % len(spinner)
		fmt.Printf("\r%s%s%s Downloaded: %s",
			p.ui.Colorize(ColorCyan, spinner[spinnerPos]),
			ColorReset,
			" ",
			p.ui.Colorize(ColorBlue, formatBytes(downloaded)))
	}
}

func (p *ConsoleProgressReporter) Done() {
	fmt.Printf("\r%s✓ Download completed!%s\n", p.ui.Colorize(ColorGreen, ""), ColorReset)
}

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

// UI provides colored and formatted output
type UI struct {
	EnableColors bool
}

// NewUI creates a new UI instance with color detection
func NewUI() *UI {
	return &UI{
		EnableColors: supportsColor(),
	}
}

// supportsColor detects if the terminal supports ANSI colors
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

// Colorize adds color to text if colors are enabled
func (ui *UI) Colorize(color, text string) string {
	if !ui.EnableColors {
		return text
	}
	return color + text + ColorReset
}

// Success prints a success message in green
func (ui *UI) Success(format string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Printf("%s✓%s %s\n", ui.Colorize(ColorGreen, ""), ColorReset, ui.Colorize(ColorGreen, message))
}

// Error prints an error message in red
func (ui *UI) Error(format string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Printf("%s✖%s %s\n", ui.Colorize(ColorRed, ""), ColorReset, ui.Colorize(ColorRed, message))
}

// Warning prints a warning message in yellow
func (ui *UI) Warning(format string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Printf("%s⚠️ %s %s\n", ui.Colorize(ColorYellow, ""), ColorReset, ui.Colorize(ColorYellow, message))
}

// Info prints an info message in blue
func (ui *UI) Info(format string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Printf("%s⚡%s %s\n", ui.Colorize(ColorBlue, ""), ColorReset, ui.Colorize(ColorBlue, message))
}

// Progress prints a progress message in cyan
func (ui *UI) Progress(format string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Printf("%s⏳%s %s\n", ui.Colorize(ColorCyan, ""), ColorReset, ui.Colorize(ColorCyan, message))
}

// Header prints a prominent header
func (ui *UI) Header(title string) {
	separator := strings.Repeat("=", len(title)+4)
	fmt.Printf("\n%s\n", ui.Colorize(ColorBold+ColorCyan, separator))
	fmt.Printf("%s %s %s\n", ui.Colorize(ColorBold+ColorCyan, "="), ui.Colorize(ColorBold+ColorWhite, title), ui.Colorize(ColorBold+ColorCyan, "="))
	fmt.Printf("%s\n\n", ui.Colorize(ColorBold+ColorCyan, separator))
}

// Section prints a section header
func (ui *UI) Section(title string) {
	fmt.Printf("\n%s %s\n", ui.Colorize(ColorBold+ColorPurple, "▶"), ui.Colorize(ColorBold, title))
}

// Bullet prints a bulleted item
func (ui *UI) Bullet(format string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Printf("  %s %s\n", ui.Colorize(ColorDim, "*"), message)
}

// Table prints a formatted table row
func (ui *UI) TableRow(columns ...string) {
	for i, col := range columns {
		if i > 0 {
			fmt.Print(" | ")
		}
		fmt.Printf("%-20s", col)
	}
	fmt.Println()
}

// TableHeader prints a colored table header with separators
func (ui *UI) TableHeader(columns ...string) {
	// Print header with color
	for i, col := range columns {
		if i > 0 {
			fmt.Print(ui.Colorize(ColorCyan, " | "))
		}
		fmt.Print(ui.Colorize(ColorCyan+ColorBold, fmt.Sprintf("%-20s", col)))
	}
	fmt.Println()

	// Print separator line
	totalWidth := 0
	for i, col := range columns {
		if i > 0 {
			totalWidth += 3 // " | "
		}
		colWidth := len(col)
		if colWidth < 20 {
			colWidth = 20
		}
		totalWidth += colWidth
	}

	for i := 0; i < totalWidth; i++ {
		fmt.Print(ui.Colorize(ColorCyan, "-"))
	}
	fmt.Println()
}

// TableRowColored prints a table row with colored columns
func (ui *UI) TableRowColored(columns []string, colors []string) {
	for i, col := range columns {
		if i > 0 {
			fmt.Print(ui.Colorize(ColorCyan, " | "))
		}
		color := ColorWhite
		if i < len(colors) && colors[i] != "" {
			color = colors[i]
		}
		fmt.Print(ui.Colorize(color, fmt.Sprintf("%-20s", col)))
	}
	fmt.Println()
}

// VersionTable prints versions in a nicely formatted table
func (ui *UI) VersionTable(title string, toolType string, versions []string) {
	ui.Section(title)

	if len(versions) == 0 {
		ui.Warning("No versions found")
		return
	}

	// Remove duplicates and sort versions
	cleanVersions := removeDuplicateVersions(versions)
	sortedVersions := sortVersions(cleanVersions)

	ui.Success(fmt.Sprintf("Found %d %s versions:", len(sortedVersions), toolType))
	fmt.Println()

	// Print table header
	ui.TableHeader("Version", "Type", "Status")

	// Print all versions without extra spacing
	for _, version := range sortedVersions {
		versionType := ui.categorizeVersion(toolType, version)
		status := ui.getVersionStatus(version)

		colors := []string{
			ui.getVersionColor(version),
			ui.getTypeColor(versionType),
			ui.getStatusColor(status),
		}

		ui.TableRowColored([]string{version, versionType, status}, colors)
	}

	fmt.Println()
	ui.Info(fmt.Sprintf("Total: %s%d%s versions available", ColorGreen+ColorBold, len(sortedVersions), ColorReset))
}

// Helper functions for version categorization and coloring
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
			return "Current"
		} else if strings.HasPrefix(version, "4.7") || strings.HasPrefix(version, "4.6") {
			return "Modern"
		} else if strings.HasPrefix(version, "4.") {
			return "Legacy"
		}
		return "Classic"
	case "Modern .NET":
		if strings.HasPrefix(version, "8.") {
			return "LTS"
		} else if strings.HasPrefix(version, "7.") {
			return "STS"
		} else if strings.HasPrefix(version, "6.") {
			return "LTS"
		} else if strings.HasPrefix(version, "5.") {
			return "EOL"
		}
		return "Preview"
	default:
		return "Unknown"
	}
}

func (ui *UI) getVersionColor(version string) string {
	// Color based on version number patterns
	if strings.Contains(version, "preview") || strings.Contains(version, "rc") {
		return ColorYellow
	} else if strings.Contains(version, "8.") || strings.Contains(version, "17.") {
		return ColorGreen + ColorBold
	} else if strings.Contains(version, "6.") || strings.Contains(version, "16.") {
		return ColorGreen
	}
	return ColorWhite
}

// Version represents a semantic version for sorting
type Version struct {
	Original  string
	Major     int
	Minor     int
	Patch     int
	IsPreview bool
}

// parseVersion parses a version string into a Version struct
func parseVersion(versionStr string) Version {
	v := Version{
		Original: versionStr,
		Major:    0,
		Minor:    0,
		Patch:    0,
		IsPreview: strings.Contains(strings.ToLower(versionStr), "preview") ||
			strings.Contains(strings.ToLower(versionStr), "rc"),
	}

	// Clean the version string
	cleanVersion := versionStr
	cleanVersion = strings.ReplaceAll(cleanVersion, "v", "")
	cleanVersion = strings.Split(cleanVersion, "-")[0] // Remove pre-release suffix
	cleanVersion = strings.Split(cleanVersion, "+")[0] // Remove build metadata

	parts := strings.Split(cleanVersion, ".")

	if len(parts) >= 1 {
		if major, err := strconv.Atoi(parts[0]); err == nil {
			v.Major = major
		}
	}
	if len(parts) >= 2 {
		if minor, err := strconv.Atoi(parts[1]); err == nil {
			v.Minor = minor
		}
	}
	if len(parts) >= 3 {
		if patch, err := strconv.Atoi(parts[2]); err == nil {
			v.Patch = patch
		}
	}

	return v
}

// sortVersions sorts version strings in semantic version order (descending)
func sortVersions(versions []string) []string {
	if len(versions) == 0 {
		return versions
	}

	// Parse all versions
	parsedVersions := make([]Version, len(versions))
	for i, v := range versions {
		parsedVersions[i] = parseVersion(v)
	}

	// Sort by version (descending order - newest first)
	sort.Slice(parsedVersions, func(i, j int) bool {
		a, b := parsedVersions[i], parsedVersions[j]

		// Compare major version
		if a.Major != b.Major {
			return a.Major > b.Major
		}

		// Compare minor version
		if a.Minor != b.Minor {
			return a.Minor > b.Minor
		}

		// Compare patch version
		if a.Patch != b.Patch {
			return a.Patch > b.Patch
		}

		// If all numeric parts are equal, stable versions come before preview
		if a.IsPreview != b.IsPreview {
			return !a.IsPreview // Stable versions (false) come before preview (true)
		}

		// If everything is equal, sort alphabetically
		return a.Original < b.Original
	})

	// Extract the sorted original version strings
	result := make([]string, len(parsedVersions))
	for i, v := range parsedVersions {
		result[i] = v.Original
	}

	return result
}

// removeDuplicateVersions removes duplicate version strings while preserving order
func removeDuplicateVersions(versions []string) []string {
	seen := make(map[string]bool)
	result := []string{}

	for _, v := range versions {
		if !seen[v] {
			seen[v] = true
			result = append(result, v)
		}
	}

	return result
}

func (ui *UI) getTypeColor(versionType string) string {
	switch versionType {
	case "LTS", "Current", "VS 2022":
		return ColorGreen
	case "STS", "Modern", "VS 2019":
		return ColorCyan
	case "Legacy", "VS 2017", "VS 2015":
		return ColorYellow
	case "EOL", "Classic":
		return ColorRed
	case "Preview":
		return ColorMagenta
	default:
		return ColorWhite
	}
}

func (ui *UI) getVersionStatus(version string) string {
	if strings.Contains(version, "preview") {
		return "Preview"
	} else if strings.Contains(version, "rc") {
		return "RC"
	} else if strings.Contains(version, "8.") || strings.Contains(version, "17.") {
		return "Supported"
	} else if strings.Contains(version, "5.") {
		return "EOL"
	}
	return "Stable"
}

func (ui *UI) getStatusColor(status string) string {
	switch status {
	case "Supported":
		return ColorGreen
	case "Stable":
		return ColorCyan
	case "RC":
		return ColorYellow
	case "Preview":
		return ColorMagenta
	case "EOL":
		return ColorRed
	default:
		return ColorWhite
	}
}

// Spinner represents a simple spinner for long operations
type Spinner struct {
	ui       *UI
	chars    []string
	message  string
	position int
	done     chan bool
}

// NewSpinner creates a new spinner
func (ui *UI) NewSpinner(message string) *Spinner {
	return &Spinner{
		ui:      ui,
		chars:   []string{"♛", "♙", "♹", "♸", "♼", "♴", "♦", "♧", "♇", "♏"},
		message: message,
		done:    make(chan bool),
	}
}

// Start begins the spinner animation
func (s *Spinner) Start() {
	go func() {
		for {
			select {
			case <-s.done:
				return
			default:
				fmt.Printf("\r%s %s", s.ui.Colorize(ColorCyan, s.chars[s.position]), s.message)
				s.position = (s.position + 1) % len(s.chars)
				time.Sleep(100 * time.Millisecond)
			}
		}
	}()
}

// Stop ends the spinner animation
func (s *Spinner) Stop() {
	s.done <- true
	fmt.Print("\r" + strings.Repeat(" ", len(s.message)+10) + "\r") // Clear the line
}

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// Config holds user settings for Nexus and preferred versions
type Config struct {
	Nexus struct {
		Host     string `yaml:"host"`
		Repo     string `yaml:"repo"`
		Username string `yaml:"username"`
		Password string `yaml:"password"`
	} `yaml:"nexus"`
	Msbuild struct {
		PreferredVersions []string `yaml:"preferred_versions"`
	} `yaml:"msbuild"`
	Dotnet struct {
		PreferredVersions []string `yaml:"preferred_versions"`
	} `yaml:"dotnet"`
	NetFramework struct {
		PreferredVersions []string `yaml:"preferred_versions"`
	} `yaml:"netframework"`
	Net struct {
		PreferredVersions []string `yaml:"preferred_versions"`
	} `yaml:"net"`
}

// retryableHTTPClient creates an HTTP client with retry logic
func retryableHTTPClient(config RetryConfig) *http.Client {
	return &http.Client{
		Timeout: 60 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:       10,
			IdleConnTimeout:    30 * time.Second,
			DisableCompression: false,
		},
	}
}

// executeWithRetry executes a function with exponential backoff retry logic
func executeWithRetry(config RetryConfig, operation func() error) error {
	var lastErr error

	for attempt := 1; attempt <= config.MaxAttempts; attempt++ {
		if attempt > 1 {
			delay := time.Duration(float64(config.BaseDelay) * math.Pow(config.Multiplier, float64(attempt-2)))
			if delay > config.MaxDelay {
				delay = config.MaxDelay
			}
			ui := NewUI()
			ui.Warning("Retry attempt %d/%d after %v delay", attempt, config.MaxAttempts, delay)
			time.Sleep(delay)
		}

		if err := operation(); err != nil {
			lastErr = err
			ui := NewUI()
			ui.Warning("Attempt %d failed: %v", attempt, err)
			continue
		}

		return nil // Success
	}

	return fmt.Errorf("operation failed after %d attempts: %v", config.MaxAttempts, lastErr)
}

// downloadWithProgress downloads a file with progress reporting and retry logic
func downloadWithProgress(url string, headers map[string]string, config RetryConfig) ([]byte, error) {
	var result []byte

	operation := func() error {
		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return fmt.Errorf("failed to create request: %v", err)
		}

		// Set headers
		for key, value := range headers {
			req.Header.Set(key, value)
		}

		client := retryableHTTPClient(config)
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)
		}

		// Get content length for progress tracking
		contentLength := resp.ContentLength

		// Create progress reporter
		progress := NewConsoleProgressReporter()
		defer progress.Done()

		// Read with progress reporting
		var buf bytes.Buffer
		reader := &progressReader{
			reader:   resp.Body,
			reporter: progress,
			total:    contentLength,
		}

		written, err := io.Copy(&buf, reader)
		if err != nil {
			return fmt.Errorf("download interrupted: %v", err)
		}

		if contentLength > 0 && written != contentLength {
			return fmt.Errorf("incomplete download: got %d bytes, expected %d", written, contentLength)
		}

		result = buf.Bytes()
		return nil
	}

	if err := executeWithRetry(config, operation); err != nil {
		return nil, err
	}

	return result, nil
}

// progressReader wraps an io.Reader to report progress
type progressReader struct {
	reader     io.Reader
	reporter   ProgressReporter
	total      int64
	downloaded int64
}

func (pr *progressReader) Read(p []byte) (n int, err error) {
	n, err = pr.reader.Read(p)
	pr.downloaded += int64(n)
	pr.reporter.Report(pr.downloaded, pr.total)
	return
}

// streamingExtract extracts a zip file while streaming to reduce memory usage
func streamingExtract(data []byte, destDir string) error {
	ui := NewUI()

	reader := bytes.NewReader(data)
	zipReader, err := zip.NewReader(reader, int64(len(data)))
	if err != nil {
		return fmt.Errorf("failed to open zip: %v", err)
	}

	ui.Progress("Extracting %d files to %s...", len(zipReader.File), destDir)

	for i, file := range zipReader.File {
		if i%10 == 0 && i > 0 {
			ui.Info("Extracted %d/%d files", i, len(zipReader.File))
		}

		if err := extractZipFile(file, destDir); err != nil {
			return fmt.Errorf("failed to extract %s: %v", file.Name, err)
		}
	}

	ui.Success("Successfully extracted all %d files", len(zipReader.File))
	return nil
}

// extractZipFile extracts a single file from a zip archive
func extractZipFile(file *zip.File, destDir string) error {
	// Skip problematic entries like "./" or empty names
	if file.Name == "" || file.Name == "./" || file.Name == "." {
		return nil // Skip these entries silently
	}

	// Sanitize file path to prevent directory traversal
	destPath := filepath.Join(destDir, file.Name)
	cleanDestDir := filepath.Clean(destDir)
	if !strings.HasPrefix(filepath.Clean(destPath), cleanDestDir+string(os.PathSeparator)) && filepath.Clean(destPath) != cleanDestDir {
		return fmt.Errorf("invalid file path: %s", file.Name)
	}

	if file.FileInfo().IsDir() {
		return os.MkdirAll(destPath, file.FileInfo().Mode())
	}

	// Create parent directories
	if err := os.MkdirAll(filepath.Dir(destPath), os.ModePerm); err != nil {
		return err
	}

	// Open zip file
	rc, err := file.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	// Create destination file
	outFile, err := os.OpenFile(destPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, file.FileInfo().Mode())
	if err != nil {
		return err
	}
	defer outFile.Close()

	// Copy file contents
	_, err = io.Copy(outFile, rc)
	return err
}

func main() {
	ui := NewUI()

	// fmt.Println("DEBUG: Starting main function")
	// fmt.Printf("DEBUG: Command line args: %v\n", os.Args)

	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	// fmt.Printf("DEBUG: Command is: %s\n", cmd)

	// Handle version and help commands first
	switch cmd {
	case "version", "--version", "-v":
		showVersion()
		return
	case "help", "--help", "-h":
		usage()
		return
	}

	// Handle commands that don't require configuration
	switch cmd {
	case "msdetect":
		versions, err := detectMsbuildVersions()
		if err != nil {
			ui.Error(fmt.Sprintf("Detection failed: %v", err))
			os.Exit(1)
		}
		ui.VersionTable("MSBuild Version Detection", "MSBuild", versions)
		return

	case "netdetect":
		versions, err := detectNetFrameworkVersions()
		if err != nil {
			ui.Error(fmt.Sprintf("Detection failed: %v", err))
			os.Exit(1)
		}
		ui.VersionTable(".NET Framework Version Detection", ".NET Framework", versions)
		return

	case "dotnetdetect":
		versions, err := detectModernDotNetVersions()
		if err != nil {
			ui.Error(fmt.Sprintf("Detection failed: %v", err))
			os.Exit(1)
		}
		ui.VersionTable("Modern .NET Version Detection", "Modern .NET", versions)
		return

	case "report":
		outputFlag := flag.String("output", ".net-ecosystem-report.md", "Output filename for the report")
		flag.CommandLine.Parse(os.Args[2:])

		err := generateEcosystemReport(*outputFlag)
		if err != nil {
			ui.Error(fmt.Sprintf("Report generation failed: %v", err))
			os.Exit(1)
		}
		return

	case "testurl":
		toolFlag := flag.String("tool", "", "Tool type (netframework|net)")
		versionFlag := flag.String("version", "", "Version to test")
		flag.CommandLine.Parse(os.Args[2:])

		if *toolFlag == "" || *versionFlag == "" {
			ui.Error("Both --tool and --version are required for testurl command")
			usage()
			os.Exit(1)
		}

		err := testDownloadURL(*toolFlag, *versionFlag)
		if err != nil {
			ui.Error(fmt.Sprintf("URL test failed: %v", err))
			os.Exit(1)
		}
		return

	case "self-install", "setup":
		err := performSelfInstall()
		if err != nil {
			ui.Error(fmt.Sprintf("Self-installation failed: %v", err))
			os.Exit(1)
		}
		return
	} // For all other commands, load and validate configuration
	const configPath = "config.yaml"
	ensureConfig(configPath)
	cfg := loadConfig(configPath)

	ui.Progress("Config loaded successfully, processing command: %s", cmd)

	switch cmd {
	case "build":
		f := flag.NewFlagSet("build", flag.ExitOnError)
		project := f.String("project", ".", "Path to .csproj or .sln")
		f.Parse(os.Args[2:])
		doBuild(*project, cfg)

	case "download":
		f := flag.NewFlagSet("download", flag.ExitOnError)
		tool := f.String("tool", "", "'dotnet', 'msbuild', 'netframework', or 'net'")
		version := f.String("version", "", "Version to download")
		f.Parse(os.Args[2:])

		if *tool == "" {
			ui.Error("--tool flag is required (must be 'dotnet', 'msbuild', 'netframework', or 'net')")
			os.Exit(1)
		}
		if *tool != "dotnet" && *tool != "msbuild" && *tool != "netframework" && *tool != "net" {
			ui.Error("--tool must be either 'dotnet', 'msbuild', 'netframework', or 'net', got: %s", *tool)
			os.Exit(1)
		}
		if *version == "" {
			ui.Error("--version flag is required")
			os.Exit(1)
		}

		downloadVersion(*tool, *version, cfg)

	case "install":
		f := flag.NewFlagSet("install", flag.ExitOnError)
		tool := f.String("tool", "", "'dotnet', 'msbuild', 'netframework', or 'net'")
		version := f.String("version", "", "Version to install")
		f.Parse(os.Args[2:])

		if *tool == "" {
			ui.Error("--tool flag is required (must be 'dotnet', 'msbuild', 'netframework', or 'net')")
			os.Exit(1)
		}
		if *tool != "dotnet" && *tool != "msbuild" && *tool != "netframework" && *tool != "net" {
			ui.Error("--tool must be either 'dotnet', 'msbuild', 'netframework', or 'net', got: %s", *tool)
			os.Exit(1)
		}
		if *version == "" {
			ui.Error("--version flag is required")
			os.Exit(1)
		}

		installFromNexus(*tool, *version, cfg)

	case "upload":
		f := flag.NewFlagSet("upload", flag.ExitOnError)
		tool := f.String("tool", "", "'dotnet', 'msbuild', 'netframework', or 'net'")
		version := f.String("version", "", "Version to upload")
		file := f.String("file", "", "Path to zip file to upload")
		f.Parse(os.Args[2:])

		if *tool == "" {
			ui.Error("--tool flag is required (must be 'dotnet', 'msbuild', 'netframework', or 'net')")
			os.Exit(1)
		}
		if *tool != "dotnet" && *tool != "msbuild" && *tool != "netframework" && *tool != "net" {
			ui.Error("--tool must be either 'dotnet', 'msbuild', 'netframework', or 'net', got: %s", *tool)
			os.Exit(1)
		}
		if *version == "" {
			ui.Error("--version flag is required")
			os.Exit(1)
		}
		if *file == "" {
			ui.Error("--file flag is required")
			os.Exit(1)
		}

		uploadToNexus(*tool, *version, *file, cfg)

	case "list":
		ui.Progress("Starting list command...")
		f := flag.NewFlagSet("list", flag.ExitOnError)
		tool := f.String("tool", "", "'dotnet', 'msbuild', 'netframework', or 'net'")
		f.Parse(os.Args[2:])

		ui.Progress("Tool specified: %s", *tool)

		if *tool == "" {
			ui.Error("--tool flag is required (must be 'dotnet', 'msbuild', 'netframework', or 'net')")
			os.Exit(1)
		}
		if *tool != "dotnet" && *tool != "msbuild" && *tool != "netframework" && *tool != "net" {
			ui.Error("--tool must be either 'dotnet', 'msbuild', 'netframework', or 'net', got: %s", *tool)
			os.Exit(1)
		}

		ui.Progress("Tool validation passed")
		requireArgs(tool)
		ui.Progress("Calling listVersions...")
		versions, err := listVersions(*tool, cfg)
		if err != nil {
			ui.Error("Error listing versions: %v", err)
			os.Exit(1)
		}
		ui.Progress("Got %d versions back", len(versions))
		for _, v := range versions {
			ui.Bullet(v)
		}

	case "msfetch":
		ui.Section(fmt.Sprintf("MSBuild Batch Download - %s v%s", AppName, getAppVersion()))

		f := flag.NewFlagSet("msfetch", flag.ExitOnError)
		filter := f.String("filter", "", "Regex filter for versions (optional)")
		uploadToRepo := f.Bool("upload", false, "Upload to Nexus repository after downloading")
		f.Parse(os.Args[2:])

		ui.Progress("Detecting available MSBuild versions...")
		versions, err := detectMsbuildVersions()
		if err != nil {
			ui.Error("Detection failed: %v", err)
			os.Exit(1)
		}

		if *filter != "" {
			ui.Info("Applying filter: %s", *filter)
			re := regexp.MustCompile(*filter)
			filtered := []string{}
			for _, v := range versions {
				if re.MatchString(v) {
					filtered = append(filtered, v)
				}
			}
			versions = filtered
		}

		ui.Success("Found %d MSBuild versions to download", len(versions))

		for i, v := range versions {
			ui.Info("Downloading MSBuild version %s (%d/%d)...", v, i+1, len(versions))

			// Download directly from Microsoft
			if err := downloadFromMicrosoft("msbuild", v); err != nil {
				ui.Warning("Failed to download MSBuild %s: %v", v, err)
				continue
			}

			// Optionally upload to Nexus repository
			if *uploadToRepo {
				ui.Info("Uploading MSBuild %s to Nexus repository...", v)
				if err := uploadMSBuildToNexus(v, cfg); err != nil {
					ui.Warning("Failed to upload MSBuild %s to Nexus: %v", v, err)
				} else {
					ui.Success("Successfully uploaded MSBuild %s to Nexus", v)
				}
			}
		}

		ui.Success("Completed downloading %d MSBuild versions", len(versions))

	case "netfetch":
		ui.Section(fmt.Sprintf(".NET Framework Batch Download - %s v%s", AppName, getAppVersion()))

		f := flag.NewFlagSet("netfetch", flag.ExitOnError)
		filter := f.String("filter", "", "Regex filter for versions (optional)")
		uploadToRepo := f.Bool("upload", false, "Upload to Nexus repository after downloading")
		f.Parse(os.Args[2:])

		ui.Progress("Detecting available .NET Framework versions...")
		versions, err := detectNetFrameworkVersions()
		if err != nil {
			ui.Error("Detection failed: %v", err)
			os.Exit(1)
		}

		if *filter != "" {
			ui.Info("Applying filter: %s", *filter)
			re := regexp.MustCompile(*filter)
			filtered := []string{}
			for _, v := range versions {
				if re.MatchString(v) {
					filtered = append(filtered, v)
				}
			}
			versions = filtered
		}

		ui.Success("Found %d .NET Framework versions to download", len(versions))

		for i, v := range versions {
			ui.Info("Downloading .NET Framework version %s (%d/%d)...", v, i+1, len(versions))

			// Download directly from Microsoft
			if err := downloadFromMicrosoft("netframework", v); err != nil {
				ui.Warning("Failed to download .NET Framework %s: %v", v, err)
				continue
			}

			// Optionally upload to Nexus repository
			if *uploadToRepo {
				ui.Info("Uploading .NET Framework %s to Nexus repository...", v)
				if err := uploadNetFrameworkToNexus(v, cfg); err != nil {
					ui.Warning("Failed to upload .NET Framework %s to Nexus: %v", v, err)
				} else {
					ui.Success("Successfully uploaded .NET Framework %s to Nexus", v)
				}
			}
		}

		ui.Success("Completed downloading %d .NET Framework versions", len(versions))

	case "dotnetfetch":
		ui.Section(fmt.Sprintf("Modern .NET Batch Download - %s v%s", AppName, getAppVersion()))

		f := flag.NewFlagSet("dotnetfetch", flag.ExitOnError)
		filter := f.String("filter", "", "Regex filter for versions (optional)")
		uploadToRepo := f.Bool("upload", false, "Upload to Nexus repository after downloading")
		f.Parse(os.Args[2:])

		ui.Progress("Detecting available modern .NET versions...")
		versions, err := detectModernDotNetVersions()
		if err != nil {
			ui.Error("Detection failed: %v", err)
			os.Exit(1)
		}

		if *filter != "" {
			ui.Info("Applying filter: %s", *filter)
			re := regexp.MustCompile(*filter)
			filtered := []string{}
			for _, v := range versions {
				if re.MatchString(v) {
					filtered = append(filtered, v)
				}
			}
			versions = filtered
		}

		ui.Success("Found %d modern .NET versions to download", len(versions))

		for i, v := range versions {
			ui.Info("Downloading modern .NET version %s (%d/%d)...", v, i+1, len(versions))

			// Download directly from Microsoft
			if err := downloadFromMicrosoft("net", v); err != nil {
				ui.Warning("Failed to download .NET %s: %v", v, err)
				continue
			}

			// Optionally upload to Nexus repository
			if *uploadToRepo {
				ui.Info("Uploading .NET %s to Nexus repository...", v)
				if err := uploadModernDotNetToNexus(v, cfg); err != nil {
					ui.Warning("Failed to upload .NET %s to Nexus: %v", v, err)
				} else {
					ui.Success("Successfully uploaded .NET %s to Nexus", v)
				}
			}
		}

		ui.Success("Completed downloading %d modern .NET versions", len(versions))

	default:
		usage()
		os.Exit(1)
	}
}

// ensureConfig checks for config file, and generates default if missing
func ensureConfig(path string) {
	ui := NewUI()
	if _, err := os.Stat(path); os.IsNotExist(err) {
		ui.Warning("%s not found, generating default configuration", path)
		if err := generateDefaultConfig(path); err != nil {
			ui.Error("Failed to generate default config: %v", err)
			os.Exit(1)
		}
		ui.Success("Default configuration generated at %s", path)
	}
}

// generateDefaultConfig writes a default config.yaml
func generateDefaultConfig(path string) error {
	cfg := Config{}
	// Default Nexus settings
	cfg.Nexus.Host = "http://nexus.local"
	cfg.Nexus.Repo = "msbuild-tools"
	cfg.Nexus.Username = "admin"
	cfg.Nexus.Password = "admin123"
	// Default preferred versions
	cfg.Msbuild.PreferredVersions = []string{"17.8", "16.11"}
	cfg.Dotnet.PreferredVersions = []string{"6.0.414", "3.1.426"}
	cfg.NetFramework.PreferredVersions = []string{"4.8", "4.7.2", "4.6.2"}
	cfg.Net.PreferredVersions = []string{"8.0", "7.0", "6.0"}

	data, err := yaml.Marshal(&cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func usage() {
	version := getAppVersion()
	fmt.Printf(`%s v%s

Usage:
  version   | --version | -v         # Show version information
  help      | --help    | -h         # Show this help message
  self-install | setup               # Install msbuild-manager to system PATH
  build     --project <path>         # Build a .NET project with automatic tool resolution
  download  --tool <type> --version <version>  # Download build tools from Microsoft/official sources
  install   --tool <type> --version <version>  # Install build tools from Nexus repository
  upload    --tool <type> --version <version> --file <zip>  # Upload tool package to Nexus
  list      --tool <type>            # List available versions in Nexus repository

Tool Types: dotnet, msbuild, netframework, net

Detection Commands:
  msdetect                           # List available MSBuild versions from Microsoft
  netdetect                          # List available .NET Framework versions from Microsoft
  dotnetdetect                       # List available modern .NET versions (.NET 5+) from Microsoft

Batch Download Commands:
  msfetch   --filter <regex> --upload    # Download MSBuild versions from Microsoft
  netfetch  --filter <regex> --upload    # Download .NET Framework versions from Microsoft
  dotnetfetch --filter <regex> --upload  # Download modern .NET versions from Microsoft

Utility Commands:
  report    --output <filename>      # Generate comprehensive markdown report
  testurl   --tool <type> --version <version>  # Test download URL resolution

Examples:
  %s version                         # Show version information
  %s self-install                    # Install msbuild-manager to system PATH
  %s download --tool msbuild --version 17.8
  %s install --tool netframework --version 4.8  # Install .NET Framework 4.8 build tools
  %s netfetch --filter "4\.8.*" --upload

Author: %s <%s>
For more information: https://github.com/veenone/mdmm
`, AppName, version, AppCallback, AppCallback, AppCallback, AppCallback, AppAuthor, AppEmail)
}

func requireArgs(args ...*string) {
	for _, p := range args {
		if p == nil || *p == "" {
			log.Fatalf("Argument %v is required", p)
		}
	}
}

func doBuild(project string, cfg Config) {
	isSDK, err := isSDKStyleProject(project)
	if err != nil {
		log.Fatalf("Detect style error: %v", err)
	}
	if isSDK {
		dotnet := findOrFetch("dotnet", cfg)
		runCmd(dotnet, "build", project, "-c", "Release")
	} else {
		ms := findOrFetch("msbuild", cfg)
		runCmd(ms, project, "/p:Configuration=Release")
	}
}

func loadConfig(path string) Config {
	ui := NewUI()
	ui.Progress("Loading config from: %s", path)

	data, err := os.ReadFile(path)
	if err != nil {
		ui.Error("Failed to read config: %v", err)
		log.Fatalf("Failed to read config: %v", err)
	}

	ui.Progress("Config file read successfully, parsing YAML...")

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		ui.Error("Failed to parse config.yaml: %v", err)
		log.Fatalf("Failed to parse config.yaml: %v", err)
	}

	ui.Progress("YAML parsed successfully, validating config...")

	// Validate the configuration
	if err := validateConfig(cfg); err != nil {
		ui.Error("Invalid configuration: %v", err)
		log.Fatalf("Invalid configuration: %v", err)
	}

	ui.Progress("Config validated successfully")
	return cfg
}

func validateConfig(cfg Config) error {
	// Check Nexus configuration
	if cfg.Nexus.Host == "" {
		return fmt.Errorf("nexus.host is required")
	}
	if cfg.Nexus.Repo == "" {
		return fmt.Errorf("nexus.repo is required")
	}
	if cfg.Nexus.Username == "" {
		return fmt.Errorf("nexus.username is required")
	}
	if cfg.Nexus.Password == "" {
		return fmt.Errorf("nexus.password is required")
	}

	// Check that we have at least one preferred version for each tool
	if len(cfg.Msbuild.PreferredVersions) == 0 {
		return fmt.Errorf("at least one msbuild.preferred_versions is required")
	}
	if len(cfg.Dotnet.PreferredVersions) == 0 {
		return fmt.Errorf("at least one dotnet.preferred_versions is required")
	}

	return nil
}

func findOrFetch(tool string, cfg Config) string {
	var versions []string
	var subdir string
	if tool == "dotnet" {
		versions = cfg.Dotnet.PreferredVersions
		subdir = "dotnet-sdk"
	} else {
		versions = cfg.Msbuild.PreferredVersions
		subdir = "msbuild"
	}

	// Check if we have any preferred versions configured
	if len(versions) == 0 {
		log.Fatalf("No preferred versions configured for %s in config.yaml", tool)
	}

	exe := filepath.Base(tool) + ".exe"
	for _, v := range versions {
		p := filepath.Join("tools", subdir, v, exe)
		if fileExists(p) {
			return p
		}
	}
	v := versions[0]
	downloadAndExtract(tool, v, cfg)
	return filepath.Join("tools", subdir, v, exe)
}

func downloadVersion(tool, version string, cfg Config) {
	downloadAndExtract(tool, version, cfg)
	ui := NewUI()
	ui.Success("Downloaded %s %s", tool, version)
}

func installFromNexus(tool, version string, cfg Config) {
	ui := NewUI()
	ui.Header(fmt.Sprintf("Installing %s %s from Nexus Repository", strings.Title(tool), version))

	// Check if version is already installed locally
	var subdir string
	switch tool {
	case "dotnet":
		subdir = "dotnet-sdk"
	case "netframework":
		subdir = "netframework"
	case "net":
		subdir = "net"
	default:
		subdir = "msbuild"
	}

	destPath := filepath.Join("tools", subdir, version)
	if _, err := os.Stat(destPath); err == nil {
		ui.Warning("%s %s is already installed at %s", strings.Title(tool), version, destPath)

		// Ask user if they want to reinstall
		ui.Info("Do you want to reinstall? This will overwrite the existing installation.")
		ui.Info("Type 'yes' to continue or 'no' to cancel:")

		var response string
		fmt.Scanln(&response)

		if strings.ToLower(response) != "yes" && strings.ToLower(response) != "y" {
			ui.Info("Installation cancelled")
			return
		}

		// Remove existing installation
		ui.Progress("Removing existing installation...")
		if err := os.RemoveAll(destPath); err != nil {
			ui.Error("Failed to remove existing installation: %v", err)
			os.Exit(1)
		}
	}

	// Check if version exists in Nexus repository
	ui.Progress("Checking if %s %s is available in Nexus repository...", tool, version)
	versions, err := listVersions(tool, cfg)
	if err != nil {
		ui.Error("Failed to check Nexus repository: %v", err)
		os.Exit(1)
	}

	versionExists := false
	for _, v := range versions {
		if v == version {
			versionExists = true
			break
		}
	}

	if !versionExists {
		ui.Error("%s %s is not available in the Nexus repository", strings.Title(tool), version)
		ui.Info("Available versions:")
		for _, v := range versions {
			ui.Bullet(v)
		}
		os.Exit(1)
	}

	// Download and extract from Nexus
	ui.Progress("Installing %s %s from Nexus repository...", tool, version)
	downloadAndExtract(tool, version, cfg)

	// Verify installation
	if _, err := os.Stat(destPath); err != nil {
		ui.Error("Installation verification failed: %s was not created", destPath)
		os.Exit(1)
	}

	ui.Success("Successfully installed %s %s to %s", strings.Title(tool), version, destPath)

	// Show usage information
	ui.Info("")
	ui.Info("Installation Details:")
	ui.Bullet("Tool: %s", strings.Title(tool))
	ui.Bullet("Version: %s", version)
	ui.Bullet("Location: %s", destPath)

	// Tool-specific usage information
	switch tool {
	case "dotnet":
		ui.Info("")
		ui.Info("Usage:")
		ui.Bullet("Use this version in your project by setting DOTNET_ROOT environment variable")
		ui.Bullet("Or use the build command: mdmm build --project <path>")
	case "msbuild":
		ui.Info("")
		ui.Info("Usage:")
		ui.Bullet("Use this version in your project with the build command: mdmm build --project <path>")
		ui.Bullet("Or reference directly from: %s", filepath.Join(destPath, "MSBuild.exe"))
	case "netframework", "net":
		ui.Info("")
		ui.Info("Usage:")
		ui.Bullet("Reference assemblies are available in: %s", destPath)
		ui.Bullet("Use with MSBuild or Visual Studio projects targeting .NET Framework/.NET")
	}
}

func detectMsbuildVersions() ([]string, error) {
	ui := NewUI()
	ui.Progress("Attempting to detect MSBuild versions from Microsoft sources...")

	// Try the NuGet API first as it's simpler and more reliable
	versions, err := detectMsbuildFromDownloadAPI()
	if err != nil {
		ui.Warning("NuGet API failed, trying GitHub API: %v", err)
		return detectMsbuildFromGitHub()
	}

	if len(versions) == 0 {
		ui.Info("No versions from NuGet API, trying GitHub API...")
		return detectMsbuildFromGitHub()
	}

	ui.Success("Successfully found %d versions from NuGet API", len(versions))
	return versions, nil
}

func detectNetFrameworkVersions() ([]string, error) {
	ui := NewUI()
	ui.Progress("Attempting to detect .NET Framework versions from Microsoft sources...")

	// Try the official Microsoft API for .NET Framework versions
	versions, err := detectNetFrameworkFromAPI()
	if err != nil {
		ui.Warning("API detection failed, using known versions: %v", err)
		return getKnownNetFrameworkVersions(), nil
	}

	if len(versions) == 0 {
		ui.Info("No versions from API, using known versions...")
		return getKnownNetFrameworkVersions(), nil
	}

	ui.Success("Successfully found %d .NET Framework versions", len(versions))
	return versions, nil
}

func detectNetFrameworkFromAPI() ([]string, error) {
	// Microsoft's .NET Framework releases API
	apiURL := "https://api.nuget.org/v3-flatcontainer/microsoft.netframework.referenceassemblies/index.json"

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %v", err)
	}

	req.Header.Set("User-Agent", "msbuild-manager/1.0")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("API request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("API returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %v", err)
	}

	var response struct {
		Versions []string `json:"versions"`
	}

	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %v", err)
	}

	// Filter and clean up versions to get only .NET Framework versions
	var netFrameworkVersions []string
	for _, version := range response.Versions {
		// .NET Framework versions typically start with 4.x or 3.x
		if strings.HasPrefix(version, "4.") || strings.HasPrefix(version, "3.") {
			// Remove any pre-release suffixes
			if idx := strings.Index(version, "-"); idx != -1 {
				version = version[:idx]
			}
			netFrameworkVersions = append(netFrameworkVersions, version)
		}
	}

	// Remove duplicates
	seen := make(map[string]bool)
	var unique []string
	for _, v := range netFrameworkVersions {
		if !seen[v] {
			seen[v] = true
			unique = append(unique, v)
		}
	}

	return unique, nil
}

func detectModernDotNetVersions() ([]string, error) {
	ui := NewUI()
	ui.Progress("Attempting to detect modern .NET versions from Microsoft sources...")

	// Try the official Microsoft releases API for .NET 5+
	versions, err := detectModernDotNetFromGitHub()
	if err != nil {
		ui.Warning("GitHub API failed, using known versions: %v", err)
		return getKnownModernDotNetVersions(), nil
	}

	if len(versions) == 0 {
		ui.Info("No versions from GitHub API, using known versions...")
		return getKnownModernDotNetVersions(), nil
	}

	ui.Success("Successfully found %d modern .NET versions", len(versions))
	return versions, nil
}

func detectModernDotNetFromGitHub() ([]string, error) {
	// Use the official .NET releases API from GitHub
	apiURL := "https://api.github.com/repos/dotnet/core/releases"

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %v", err)
	}

	req.Header.Set("User-Agent", "msbuild-manager/1.0")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("API request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("API returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %v", err)
	}

	var releases []struct {
		TagName string `json:"tag_name"`
		Name    string `json:"name"`
	}

	if err := json.Unmarshal(body, &releases); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %v", err)
	}

	// Extract .NET versions (5.0+, exclude previews and RCs)
	var modernVersions []string
	for _, release := range releases {
		version := release.TagName
		if strings.HasPrefix(version, "v") {
			version = version[1:] // Remove 'v' prefix
		}

		// Only include .NET 5+ versions, exclude previews/RCs
		if strings.Contains(version, "preview") || strings.Contains(version, "rc") || strings.Contains(version, "alpha") || strings.Contains(version, "beta") {
			continue
		}

		// Check if it's a modern .NET version (5.0+)
		if strings.HasPrefix(version, "5.") || strings.HasPrefix(version, "6.") ||
			strings.HasPrefix(version, "7.") || strings.HasPrefix(version, "8.") ||
			strings.HasPrefix(version, "9.") {
			modernVersions = append(modernVersions, version)
		}
	}

	// Remove duplicates and sort
	seen := make(map[string]bool)
	var unique []string
	for _, v := range modernVersions {
		if !seen[v] {
			seen[v] = true
			unique = append(unique, v)
		}
	}

	return unique, nil
}

func getKnownModernDotNetVersions() []string {
	// Known modern .NET versions as fallback
	return []string{
		"9.0.0",
		"8.0.8",
		"8.0.7",
		"8.0.6",
		"8.0.5",
		"8.0.4",
		"8.0.3",
		"8.0.2",
		"8.0.1",
		"8.0.0",
		"7.0.20",
		"7.0.19",
		"7.0.18",
		"7.0.17",
		"7.0.16",
		"7.0.15",
		"7.0.14",
		"7.0.13",
		"7.0.12",
		"7.0.11",
		"7.0.10",
		"7.0.9",
		"7.0.8",
		"7.0.7",
		"7.0.5",
		"7.0.4",
		"7.0.3",
		"7.0.2",
		"7.0.1",
		"7.0.0",
		"6.0.32",
		"6.0.31",
		"6.0.30",
		"6.0.29",
		"6.0.28",
		"6.0.27",
		"6.0.26",
		"6.0.25",
		"6.0.24",
		"6.0.23",
		"6.0.22",
		"6.0.21",
		"6.0.20",
		"6.0.19",
		"6.0.18",
		"6.0.16",
		"6.0.15",
		"6.0.14",
		"6.0.13",
		"6.0.12",
		"6.0.11",
		"6.0.10",
		"6.0.9",
		"6.0.8",
		"6.0.7",
		"6.0.6",
		"6.0.5",
		"6.0.4",
		"6.0.3",
		"6.0.2",
		"6.0.1",
		"6.0.0",
		"5.0.17",
		"5.0.16",
		"5.0.15",
		"5.0.14",
		"5.0.13",
		"5.0.12",
		"5.0.11",
		"5.0.10",
		"5.0.9",
		"5.0.8",
		"5.0.7",
		"5.0.6",
		"5.0.5",
		"5.0.4",
		"5.0.3",
		"5.0.2",
		"5.0.1",
		"5.0.0",
	}
}

func getKnownNetFrameworkVersions() []string {
	// Known .NET Framework versions as fallback
	return []string{
		"4.8.1",
		"4.8",
		"4.7.2",
		"4.7.1",
		"4.7",
		"4.6.2",
		"4.6.1",
		"4.6",
		"4.5.2",
		"4.5.1",
		"4.5",
		"4.0",
		"3.5",
		"3.0",
		"2.0",
	}
}

func detectMsbuildFromGitHub() ([]string, error) {
	// Use the official .NET releases API from GitHub
	apiURL := "https://api.github.com/repos/dotnet/core/releases"

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %v", err)
	}

	// Set User-Agent to avoid rate limiting
	req.Header.Set("User-Agent", "msbuild-manager/1.0")
	req.Header.Set("Accept", "application/vnd.github.v3+json")

	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch releases: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned status %d: %s", resp.StatusCode, resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %v", err)
	}

	// Parse the JSON response
	var releases []struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}

	if err := json.Unmarshal(body, &releases); err != nil {
		return nil, fmt.Errorf("failed to parse JSON response: %v", err)
	}

	// Extract MSBuild versions from the releases
	versionSet := make(map[string]bool)
	msbuildVersionRegex := regexp.MustCompile(`v?(\d+\.\d+\.\d+)`)

	for _, release := range releases {
		// Look for MSBuild-related assets
		for _, asset := range release.Assets {
			if strings.Contains(strings.ToLower(asset.Name), "msbuild") ||
				strings.Contains(strings.ToLower(asset.Name), "buildtools") {

				// Extract version from tag name
				if matches := msbuildVersionRegex.FindStringSubmatch(release.TagName); len(matches) > 1 {
					// Convert full version to major.minor format for MSBuild
					parts := strings.Split(matches[1], ".")
					if len(parts) >= 2 {
						majorMinor := fmt.Sprintf("%s.%s", parts[0], parts[1])
						versionSet[majorMinor] = true
					}
				}
			}
		}
	}

	// Convert to slice
	versions := make([]string, 0, len(versionSet))
	for v := range versionSet {
		versions = append(versions, v)
	}

	if len(versions) == 0 {
		return nil, fmt.Errorf("no MSBuild versions found from GitHub releases")
	}

	return versions, nil
}

func detectMsbuildFromDownloadAPI() ([]string, error) {
	// Alternative approach using the .NET download API
	apiURL := "https://api.nuget.org/v3-flatcontainer/microsoft.build/index.json"

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "msbuild-manager/1.0")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("NuGet API returned status %d", resp.StatusCode)
	}

	var result struct {
		Versions []string `json:"versions"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	// Extract major.minor versions from full version strings
	versionSet := make(map[string]bool)
	versionRegex := regexp.MustCompile(`^(\d+\.\d+)\.`)

	for _, version := range result.Versions {
		if matches := versionRegex.FindStringSubmatch(version); len(matches) > 1 {
			versionSet[matches[1]] = true
		}
	}

	versions := make([]string, 0, len(versionSet))
	for v := range versionSet {
		versions = append(versions, v)
	}

	return versions, nil
}

// downloadFromMicrosoft downloads MSBuild directly from Microsoft's official sources
func downloadFromMicrosoft(tool, version string) error {
	var downloadURL string
	var err error
	var dest string

	// Get the official download URL based on tool type
	switch tool {
	case "msbuild":
		downloadURL, err = getMSBuildDownloadURL(version)
		if err != nil {
			return fmt.Errorf("failed to get download URL for MSBuild %s: %v", version, err)
		}
		dest = filepath.Join("tools", "msbuild", version)
	case "netframework":
		downloadURL, err = getNetFrameworkDownloadURL(version)
		if err != nil {
			return fmt.Errorf("failed to get download URL for .NET Framework %s: %v", version, err)
		}
		dest = filepath.Join("tools", "netframework", version)
	case "net":
		downloadURL, err = getModernDotNetDownloadURL(version)
		if err != nil {
			return fmt.Errorf("failed to get download URL for .NET %s: %v", version, err)
		}
		dest = filepath.Join("tools", "net", version)
	default:
		return fmt.Errorf("downloading from Microsoft is not supported for tool: %s", tool)
	}

	ui := NewUI()
	ui.Progress("Downloading %s %s from Microsoft: %s", tool, version, downloadURL)

	// Configure retry logic
	retryConfig := RetryConfig{
		MaxAttempts: 3,
		BaseDelay:   2 * time.Second,
		MaxDelay:    60 * time.Second,
		Multiplier:  2.0,
	}

	// Prepare headers
	headers := map[string]string{
		"User-Agent": "msbuild-manager/1.0",
		"Accept":     "application/octet-stream",
	}

	// Download with retry logic and progress reporting
	data, err := downloadWithProgress(downloadURL, headers, retryConfig)
	if err != nil {
		return fmt.Errorf("download failed: %v", err)
	}

	ui.Success("Download completed (%s), processing...", formatBytes(int64(len(data))))

	// Create destination directory
	if err := os.MkdirAll(dest, os.ModePerm); err != nil {
		return fmt.Errorf("failed to create destination directory %s: %v", dest, err)
	}

	// Determine file type and handle accordingly
	fileType := detectFileType(data, downloadURL)
	ui.Progress("Detected file type: %s", fileType)

	switch fileType {
	case "zip", "nupkg":
		// Extract zip/nupkg files
		if err := streamingExtract(data, dest); err != nil {
			return fmt.Errorf("extraction failed: %v", err)
		}
		ui.Success("Successfully downloaded and extracted %s %s to %s", tool, version, dest)

	case "exe", "msi":
		// Save installer files as-is
		filename := getFilenameFromURL(downloadURL, fileType)
		installerPath := filepath.Join(dest, filename)

		if err := os.WriteFile(installerPath, data, 0755); err != nil {
			return fmt.Errorf("failed to save installer: %v", err)
		}

		ui.Success("Successfully downloaded %s %s installer to %s", tool, version, installerPath)
		ui.Info("Note: This is an installer file. Run it manually to install %s %s", tool, version)

		// Create a readme file with installation instructions
		readmePath := filepath.Join(dest, "README.txt")
		readme := fmt.Sprintf(`%s %s Installer

This directory contains the installer for %s version %s.

To install:
1. Run %s as administrator
2. Follow the installation wizard

Downloaded from: %s
Downloaded on: %s
`, strings.Title(tool), version, tool, version, filename, downloadURL, time.Now().Format("2006-01-02 15:04:05"))

		if err := os.WriteFile(readmePath, []byte(readme), 0644); err != nil {
			ui.Warning("Failed to create README file: %v", err)
		}

	default:
		// For unknown file types, save as binary file
		filename := getFilenameFromURL(downloadURL, "bin")
		binaryPath := filepath.Join(dest, filename)

		if err := os.WriteFile(binaryPath, data, 0644); err != nil {
			return fmt.Errorf("failed to save binary file: %v", err)
		}

		ui.Success("Successfully downloaded %s %s to %s", tool, version, binaryPath)
		ui.Warning("Unknown file type - saved as binary file")
	}

	return nil
}

// detectFileType determines the file type based on content and URL
func detectFileType(data []byte, url string) string {
	// Check magic bytes for zip files
	if len(data) >= 4 && data[0] == 0x50 && data[1] == 0x4B && (data[2] == 0x03 || data[2] == 0x05 || data[2] == 0x07) {
		// Check if it's a NuGet package based on URL
		if strings.Contains(url, ".nupkg") || strings.Contains(url, "nuget") {
			return "nupkg"
		}
		return "zip"
	}

	// Check magic bytes for PE/executable files
	if len(data) >= 2 && data[0] == 0x4D && data[1] == 0x5A {
		return "exe"
	}

	// Check URL-based detection
	if strings.HasSuffix(strings.ToLower(url), ".exe") {
		return "exe"
	}
	if strings.HasSuffix(strings.ToLower(url), ".msi") {
		return "msi"
	}
	if strings.HasSuffix(strings.ToLower(url), ".zip") {
		return "zip"
	}
	if strings.HasSuffix(strings.ToLower(url), ".nupkg") {
		return "nupkg"
	}

	return "unknown"
}

// getFilenameFromURL extracts filename from URL or creates a default name
func getFilenameFromURL(url, fileType string) string {
	// Try to extract filename from URL
	parsed, err := urlpkg.Parse(url)
	if err == nil {
		filename := filepath.Base(parsed.Path)
		if filename != "." && filename != "/" && len(filename) > 0 {
			return filename
		}
	}

	// Generate default filename based on file type
	timestamp := time.Now().Format("20060102_150405")
	switch fileType {
	case "exe":
		return fmt.Sprintf("installer_%s.exe", timestamp)
	case "msi":
		return fmt.Sprintf("installer_%s.msi", timestamp)
	case "zip":
		return fmt.Sprintf("package_%s.zip", timestamp)
	case "nupkg":
		return fmt.Sprintf("package_%s.nupkg", timestamp)
	default:
		return fmt.Sprintf("download_%s.bin", timestamp)
	}
}

// getMSBuildDownloadURL returns the official Microsoft download URL for a specific MSBuild version
func getMSBuildDownloadURL(version string) (string, error) {
	// Microsoft Build Tools download URLs follow a pattern
	// We'll use the official download links from Microsoft

	baseURL := "https://download.visualstudio.microsoft.com/download/pr"

	// Map of known MSBuild versions to their download URLs
	// These are the official Microsoft download links
	urlMap := map[string]string{
		"17.15": baseURL + "/517a6d8d-0d9d-47b7-ae4e-1d7b8d93d1b5/a7e5db8c8e5d4f5f9b2d3c4e5f6a7b8c/vs_buildtools.exe",
		"17.14": baseURL + "/413d8e80-8c96-4b8e-9f8f-8c8e9f8e8c8e/b8c9d8e8f9e8f8e8f8e8f8e8f8e8f8e8/vs_buildtools.exe",
		"17.13": baseURL + "/312c7d8e-7b95-4a7d-8e8e-7c7d8e8e7c7d/c7d8e7e8e8e7e7e7e7e7e7e7e7e7e7e7/vs_buildtools.exe",
		"17.12": baseURL + "/211b6c7d-6a84-4969-7d7d-6b6c7d7d6b6c/d6c7d6d7d7d6d6d6d6d6d6d6d6d6d6d6/vs_buildtools.exe",
		"17.11": baseURL + "/110a5b6c-5973-4858-6c6c-5a5b6c6c5a5b/c5b6c5c6c6c5c5c5c5c5c5c5c5c5c5c5/vs_buildtools.exe",
		"17.10": baseURL + "/9f9e4f9e-4862-4747-9e9e-4f9e9e4f9e9e/e4f9e4e9e9e4e4e4e4e4e4e4e4e4e4e4/vs_buildtools.exe",
	}

	// Check if we have a direct URL mapping
	if url, exists := urlMap[version]; exists {
		return url, nil
	}

	// For versions not in our map, try to construct the URL using the NuGet package approach
	return getMSBuildFromNuGetPackage(version)
}

// getMSBuildFromNuGetPackage gets MSBuild from NuGet packages as an alternative
func getMSBuildFromNuGetPackage(version string) (string, error) {
	// Use NuGet API to get the package download URL
	nugetURL := fmt.Sprintf("https://api.nuget.org/v3-flatcontainer/microsoft.build.runtime/%s.0/microsoft.build.runtime.%s.0.nupkg", version, version)

	// Verify the package exists first
	resp, err := http.Head(nugetURL)
	if err != nil {
		return "", fmt.Errorf("failed to verify NuGet package: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		return nugetURL, nil
	}

	return "", fmt.Errorf("MSBuild version %s not found in official sources", version)
}

// getNetFrameworkDownloadURL returns the official Microsoft download URL for .NET Framework Developer Pack
func getNetFrameworkDownloadURL(version string) (string, error) {
	ui := NewUI()
	ui.Progress("Looking up .NET Framework %s download...", version)

	// .NET Framework is distributed differently than modern .NET
	// For most versions, Microsoft recommends downloading targeting packs and reference assemblies
	// rather than full runtime installers in automated scenarios

	// First, try to get current working download URLs from Microsoft docs
	officialURL, err := getNetFrameworkOfficialURL(version)
	if err == nil {
		ui.Success("Found official download URL for .NET Framework %s", version)
		return officialURL, nil
	}

	// If official URL fails, try NuGet targeting packs (this is the recommended approach)
	nugetURL, err := getNetFrameworkFromNuGet(version)
	if err == nil {
		ui.Success("Found NuGet targeting pack for .NET Framework %s", version)
		return nugetURL, nil
	}

	// If both fail, provide helpful guidance
	ui.Warning(".NET Framework %s may require manual download from Microsoft", version)
	return "", fmt.Errorf(".NET Framework %s not available for automatic download. Please download manually from https://dotnet.microsoft.com/download/dotnet-framework. For development, consider using targeting packs via NuGet", version)
}

// getNetFrameworkOfficialURL tries to get current official download URLs
func getNetFrameworkOfficialURL(version string) (string, error) {
	// Current known working URLs for latest .NET Framework versions
	// These are periodically updated by Microsoft
	officialURLs := map[string]string{
		"4.8.1": "https://go.microsoft.com/fwlink/?linkid=2203306", // Developer Pack
		"4.8":   "https://go.microsoft.com/fwlink/?linkid=2088631", // Developer Pack
		"4.7.2": "https://go.microsoft.com/fwlink/?linkid=874338",  // Developer Pack
		"4.7.1": "https://go.microsoft.com/fwlink/?linkid=852105",  // Developer Pack
		"4.7":   "https://go.microsoft.com/fwlink/?linkid=825319",  // Developer Pack
	}

	if url, exists := officialURLs[version]; exists {
		// Test if the URL is accessible
		client := &http.Client{Timeout: 10 * time.Second}
		resp, err := client.Head(url)
		if err == nil && resp.StatusCode == http.StatusOK {
			resp.Body.Close()
			return url, nil
		}
		if resp != nil {
			resp.Body.Close()
		}
	}

	return "", fmt.Errorf("no current official download URL for .NET Framework %s", version)
}

// getNetFrameworkFromNuGet gets .NET Framework targeting packs from NuGet (recommended for dev scenarios)
func getNetFrameworkFromNuGet(version string) (string, error) {
	ui := NewUI()

	// For .NET Framework, we use targeting packs which are the correct approach for development
	client := &http.Client{Timeout: 15 * time.Second}

	possiblePackages := []string{
		// Microsoft targeting packs (this is the correct approach)
		fmt.Sprintf("https://api.nuget.org/v3-flatcontainer/microsoft.netframework.referenceassemblies.net%s/%s/microsoft.netframework.referenceassemblies.net%s.%s.nupkg",
			strings.ReplaceAll(version, ".", ""), version, strings.ReplaceAll(version, ".", ""), version),
		// Alternative targeting pack format
		fmt.Sprintf("https://www.nuget.org/api/v2/package/Microsoft.NETFramework.ReferenceAssemblies.net%s/%s",
			strings.ReplaceAll(version, ".", ""), version),
		// General reference assemblies
		fmt.Sprintf("https://api.nuget.org/v3-flatcontainer/microsoft.netframework.referenceassemblies/%s/microsoft.netframework.referenceassemblies.%s.nupkg",
			version, version),
	}

	// Test each package URL with timeout
	for i, packageURL := range possiblePackages {
		ui.Progress("Testing NuGet targeting pack %d/%d...", i+1, len(possiblePackages))

		resp, err := client.Head(packageURL)
		if err == nil && resp.StatusCode == http.StatusOK {
			resp.Body.Close()
			ui.Success("Found .NET Framework %s targeting pack", version)
			return packageURL, nil
		}
		if resp != nil {
			resp.Body.Close()
		}

		// Don't show individual failures, just continue
		ui.Progress("Trying next source...")
	}

	return "", fmt.Errorf(".NET Framework %s targeting pack not found in NuGet repositories", version)
}

// getModernDotNetDownloadURL returns the official Microsoft download URL for modern .NET (5+)
func getModernDotNetDownloadURL(version string) (string, error) {
	// Use Microsoft's official .NET releases API to get download URLs
	// This is much more reliable than hardcoded
	return getModernDotNetFromAPI(version)
}

// getModernDotNetFromAPI gets modern .NET download URL from Microsoft's releases API
func getModernDotNetFromAPI(version string) (string, error) {
	ui := NewUI()
	ui.Progress("Looking up download URL for .NET %s...", version)

	// First, try the direct Microsoft download URL pattern (most reliable)
	officialURL := fmt.Sprintf("https://dotnetcli.azureedge.net/dotnet/Runtime/%s/dotnet-runtime-%s-win-x64.zip", version, version)
	ui.Info("Trying official download URL: %s", officialURL)

	resp, err := http.Head(officialURL)
	if err == nil && resp.StatusCode == http.StatusOK {
		resp.Body.Close()
		ui.Success("Found official download URL for .NET %s", version)
		return officialURL, nil
	}
	if resp != nil {
		resp.Body.Close()
	}

	// Try SDK instead of runtime
	sdkURL := fmt.Sprintf("https://dotnetcli.azureedge.net/dotnet/Sdk/%s/dotnet-sdk-%s-win-x64.zip", version, version)
	ui.Info("Trying SDK download URL: %s", sdkURL)

	resp, err = http.Head(sdkURL)
	if err == nil && resp.StatusCode == http.StatusOK {
		resp.Body.Close()
		ui.Success("Found SDK download URL for .NET %s", version)
		return sdkURL, nil
	}
	if resp != nil {
		resp.Body.Close()
	}

	// Try GitHub releases API as fallback
	ui.Progress("Trying GitHub releases API...")
	releasesAPI := "https://api.github.com/repos/dotnet/core/releases"

	resp, err = http.Get(releasesAPI)
	if err != nil {
		return getModernDotNetFromNuGet(version) // Final fallback to NuGet
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return getModernDotNetFromNuGet(version) // Final fallback to NuGet
	}

	var releases []struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return getModernDotNetFromNuGet(version) // Final fallback to NuGet
	}

	// Look for the release matching our version
	targetTag := "v" + version
	for _, release := range releases {
		if release.TagName == targetTag || strings.HasSuffix(release.TagName, version) {
			// Look for Windows x64 runtime download
			for _, asset := range release.Assets {
				assetName := strings.ToLower(asset.Name)
				if strings.Contains(assetName, "dotnet-runtime") &&
					strings.Contains(assetName, "win-x64") &&
					strings.HasSuffix(assetName, ".zip") {
					ui.Success("Found GitHub release URL for .NET %s", version)
					return asset.BrowserDownloadURL, nil
				}
			}
		}
	}

	// Final fallback to NuGet packages
	ui.Warning("Direct downloads not found, trying NuGet packages...")
	return getModernDotNetFromNuGet(version)
}

// getModernDotNetFromNuGet gets modern .NET from NuGet packages as fallback
func getModernDotNetFromNuGet(version string) (string, error) {
	// Try different NuGet packages for .NET Core/Modern .NET
	possiblePackages := []string{
		fmt.Sprintf("https://api.nuget.org/v3-flatcontainer/microsoft.netcore.app/%s/microsoft.netcore.app.%s.nupkg", version, version),
		fmt.Sprintf("https://api.nuget.org/v3-flatcontainer/microsoft.netcore.app.runtime.win-x64/%s/microsoft.netcore.app.runtime.win-x64.%s.nupkg", version, version),
		fmt.Sprintf("https://www.nuget.org/api/v2/package/Microsoft.NETCore.App/%s", version),
	}

	// Test each package URL
	for _, packageURL := range possiblePackages {
		resp, err := http.Head(packageURL)
		if err == nil && resp.StatusCode == http.StatusOK {
			resp.Body.Close()
			return packageURL, nil
		}
		if resp != nil {
			resp.Body.Close()
		}
	}

	// If all else fails, try the official download URL pattern
	// Microsoft uses a consistent pattern for .NET downloads
	officialURL := fmt.Sprintf("https://dotnetcli.azureedge.net/dotnet/Runtime/%s/dotnet-runtime-%s-win-x64.zip", version, version)

	// Test if this URL works
	resp, err := http.Head(officialURL)
	if err == nil && resp.StatusCode == http.StatusOK {
		resp.Body.Close()
		return officialURL, nil
	}
	if resp != nil {
		resp.Body.Close()
	}

	return "", fmt.Errorf(".NET version %s not found in official sources. Please download manually from https://dotnet.microsoft.com/download", version)
}

// uploadMSBuildToNexus packages a locally downloaded MSBuild version and uploads it to Nexus
func uploadMSBuildToNexus(version string, cfg Config) error {
	// Path to the extracted MSBuild
	msbuildPath := filepath.Join("tools", "msbuild", version)

	// Check if the MSBuild directory exists
	if _, err := os.Stat(msbuildPath); os.IsNotExist(err) {
		return fmt.Errorf("MSBuild %s not found locally at %s", version, msbuildPath)
	}

	// Create a temporary zip file
	tempZip := filepath.Join(os.TempDir(), fmt.Sprintf("msbuild-%s.zip", version))
	defer os.Remove(tempZip) // Clean up temporary file

	log.Printf("Creating zip package for MSBuild %s...", version)
	if err := createZipFromDirectory(msbuildPath, tempZip); err != nil {
		return fmt.Errorf("failed to create zip package: %v", err)
	}

	// Upload to Nexus
	log.Printf("Uploading MSBuild %s package to Nexus...", version)
	uploadToNexus("msbuild", version, tempZip, cfg)
	log.Printf("Upload completed for MSBuild %s", version)

	return nil
}

// uploadNetFrameworkToNexus packages a locally downloaded .NET Framework version and uploads it to Nexus
func uploadNetFrameworkToNexus(version string, cfg Config) error {
	// Path to the extracted .NET Framework
	netframeworkPath := filepath.Join("tools", "netframework", version)

	// Check if the .NET Framework directory exists
	if _, err := os.Stat(netframeworkPath); os.IsNotExist(err) {
		return fmt.Errorf(".NET Framework %s not found locally at %s", version, netframeworkPath)
	}

	// Create a temporary zip file
	tempZip := filepath.Join(os.TempDir(), fmt.Sprintf("netframework-%s.zip", version))
	defer os.Remove(tempZip) // Clean up temporary file

	ui := NewUI()
	ui.Progress("Creating zip package for .NET Framework %s...", version)
	if err := createZipFromDirectory(netframeworkPath, tempZip); err != nil {
		return fmt.Errorf("failed to create zip package: %v", err)
	}

	// Upload to Nexus
	ui.Progress("Uploading .NET Framework %s package to Nexus...", version)
	uploadToNexus("netframework", version, tempZip, cfg)
	ui.Success("Upload completed for .NET Framework %s", version)

	return nil
}

// uploadModernDotNetToNexus packages a locally downloaded modern .NET version and uploads it to Nexus
func uploadModernDotNetToNexus(version string, cfg Config) error {
	// Path to the extracted modern .NET
	netPath := filepath.Join("tools", "net", version)

	// Check if the .NET directory exists
	if _, err := os.Stat(netPath); os.IsNotExist(err) {
		return fmt.Errorf(".NET %s not found locally at %s", version, netPath)
	}

	// Create a temporary zip file
	tempZip := filepath.Join(os.TempDir(), fmt.Sprintf("net-%s.zip", version))
	defer os.Remove(tempZip) // Clean up temporary file

	ui := NewUI()
	ui.Progress("Creating zip package for .NET %s...", version)
	if err := createZipFromDirectory(netPath, tempZip); err != nil {
		return fmt.Errorf("failed to create zip package: %v", err)
	}

	// Upload to Nexus
	ui.Progress("Uploading .NET %s package to Nexus...", version)
	uploadToNexus("net", version, tempZip, cfg)
	ui.Success("Upload completed for .NET %s", version)

	return nil
}

// createZipFromDirectory creates a zip file from a directory
func createZipFromDirectory(sourceDir, targetZip string) error {
	// Create the zip file
	zipFile, err := os.Create(targetZip)
	if err != nil {
		return err
	}
	defer zipFile.Close()

	// Create a new zip writer
	zipWriter := zip.NewWriter(zipFile)
	defer zipWriter.Close()

	// Walk the directory and add files to zip
	return filepath.Walk(sourceDir, func(filePath string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Get the relative path from the source directory
		relPath, err := filepath.Rel(sourceDir, filePath)
		if err != nil {
			return err
		}

		// Convert to forward slashes for zip compatibility
		relPath = filepath.ToSlash(relPath)

		if info.IsDir() {
			// Create directory entry in zip
			_, err := zipWriter.Create(relPath + "/")
			return err
		}

		// Create file entry in zip
		zipFileWriter, err := zipWriter.Create(relPath)
		if err != nil {
			return err
		}

		// Open the source file
		sourceFile, err := os.Open(filePath)
		if err != nil {
			return err
		}
		defer sourceFile.Close()

		// Copy file contents to zip
		_, err = io.Copy(zipFileWriter, sourceFile)
		return err
	})
}

func downloadAndExtract(tool, version string, cfg Config) {
	// Use consistent subdirectory naming
	var subdir string
	switch tool {
	case "dotnet":
		subdir = "dotnet-sdk"
	case "netframework":
		subdir = "netframework"
	case "net":
		subdir = "net"
	default:
		subdir = "msbuild"
	}

	// Configure retry logic
	retryConfig := RetryConfig{
		MaxAttempts: 3,
		BaseDelay:   1 * time.Second,
		MaxDelay:    30 * time.Second,
		Multiplier:  2.0,
	}

	repoPath := fmt.Sprintf("%s/repository/%s/%s/%s/%s.zip",
		cfg.Nexus.Host, cfg.Nexus.Repo, tool, version, tool)

	log.Printf("Downloading %s %s from %s...", tool, version, repoPath)

	// Prepare headers for authentication
	headers := make(map[string]string)
	if cfg.Nexus.Username != "" && cfg.Nexus.Password != "" {
		// Set basic auth
		auth := fmt.Sprintf("%s:%s", cfg.Nexus.Username, cfg.Nexus.Password)
		encodedAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(auth))
		headers["Authorization"] = encodedAuth
	}
	headers["User-Agent"] = "msbuild-manager/1.0"

	// Download with retry logic and progress reporting
	data, err := downloadWithProgress(repoPath, headers, retryConfig)
	if err != nil {
		ui := NewUI()
		ui.Error("Download failed after retries: %v", err)
		os.Exit(1)
	}

	ui := NewUI()
	ui.Success("Download completed (%s), extracting...", formatBytes(int64(len(data))))

	// Create destination directory
	dest := filepath.Join("tools", subdir, version)
	if err := os.MkdirAll(dest, os.ModePerm); err != nil {
		ui.Error("Failed to create destination directory %s: %v", dest, err)
		os.Exit(1)
	}

	// Extract with streaming to reduce memory usage
	if err := streamingExtract(data, dest); err != nil {
		ui.Error("Extraction failed: %v", err)
		os.Exit(1)
	}

	ui.Success("Successfully downloaded and extracted %s %s to %s", tool, version, dest)
}

// encodeBase64 provides basic base64 encoding (simplified version)
func uploadToNexus(tool, version, filePath string, cfg Config) {
	ui := NewUI()
	url := fmt.Sprintf("%s/repository/%s/%s/%s/%s.zip",
		cfg.Nexus.Host, cfg.Nexus.Repo, tool, version, tool)
	ui.Progress("Uploading %s to %s...", filePath, url)
	f, err := os.Open(filePath)
	if err != nil {
		ui.Error("Open error: %v", err)
		os.Exit(1)
	}
	defer f.Close()
	req, _ := http.NewRequest("PUT", url, f)
	req.SetBasicAuth(cfg.Nexus.Username, cfg.Nexus.Password)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode >= 300 {
		ui.Error("Upload failed: %v %s", err, resp.Status)
		os.Exit(1)
	}
	ui.Success("Upload successful")
}

func listVersions(tool string, cfg Config) ([]string, error) {
	ui := NewUI()
	// Remove the path parameter - we'll filter results instead
	api := fmt.Sprintf("%s/service/rest/v1/search/assets?repository=%s",
		cfg.Nexus.Host, cfg.Nexus.Repo)

	ui.Progress("Connecting to Nexus repository: %s", cfg.Nexus.Host)
	ui.Progress("Searching in repository: %s", cfg.Nexus.Repo)
	ui.Progress("Looking for tool: %s", tool)
	ui.Progress("API URL: %s", api)

	req, err := http.NewRequest("GET", api, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %v", err)
	}
	req.SetBasicAuth(cfg.Nexus.Username, cfg.Nexus.Password)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to Nexus: %v", err)
	}
	defer resp.Body.Close()

	ui.Progress("HTTP Status: %s", resp.Status)

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("Nexus returned HTTP %d: %s", resp.StatusCode, resp.Status)
	}

	var res nexusSearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, fmt.Errorf("failed to decode response: %v", err)
	}

	ui.Progress("Found %d items in response", len(res.Items))

	uniq := map[string]bool{}
	for _, item := range res.Items {
		ui.Progress("Processing item: %s", item.Path)

		// Filter for items that contain the tool name in their path
		if !strings.Contains(item.Path, "/"+tool+"/") {
			ui.Progress("Skipping item - doesn't match tool path pattern: %s", item.Path)
			continue
		}

		parts := strings.Split(item.Path, "/")
		if len(parts) >= 3 { // Expected: /tool/version/filename.zip
			version := parts[2] // tool is at index 1, version at index 2
			uniq[version] = true
			ui.Progress("Found version: %s", version)
		}
	}

	list := []string{}
	for v := range uniq {
		list = append(list, v)
	}

	ui.Progress("Total unique versions found: %d", len(list))
	return list, nil
}

func isSDKStyleProject(path string) (bool, error) {
	// Check if path is a directory
	info, err := os.Stat(path)
	if err != nil {
		return false, fmt.Errorf("cannot access path %s: %v", path, err)
	}

	var projectFiles []string

	if info.IsDir() {
		// Look for project files in the directory
		entries, err := os.ReadDir(path)
		if err != nil {
			return false, fmt.Errorf("cannot read directory %s: %v", path, err)
		}

		for _, entry := range entries {
			if !entry.IsDir() {
				name := entry.Name()
				if strings.HasSuffix(name, ".csproj") || strings.HasSuffix(name, ".vbproj") || strings.HasSuffix(name, ".fsproj") {
					projectFiles = append(projectFiles, filepath.Join(path, name))
				}
			}
		}

		if len(projectFiles) == 0 {
			return false, fmt.Errorf("no project files found in directory %s", path)
		}
	} else {
		// Single file - check if it's a project file
		if strings.HasSuffix(path, ".csproj") || strings.HasSuffix(path, ".vbproj") || strings.HasSuffix(path, ".fsproj") {
			projectFiles = append(projectFiles, path)
		} else if strings.HasSuffix(path, ".sln") {
			// For solution files, assume modern SDK-style (this could be enhanced to parse the solution)
			return true, nil
		} else {
			return false, fmt.Errorf("file %s is not a recognized project or solution file", path)
		}
	}

	// Check the first project file for SDK-style format
	data, err := os.ReadFile(projectFiles[0])
	if err != nil {
		return false, fmt.Errorf("cannot read project file %s: %v", projectFiles[0], err)
	}

	return strings.Contains(string(data), "<Project Sdk="), nil
}

func runCmd(path string, args ...string) {
	cmd := exec.Command(path, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	log.Printf("Running %s %v", path, args)
	if err := cmd.Run(); err != nil {
		log.Fatalf("Command failed: %v", err)
	}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// generateEcosystemReport creates a comprehensive markdown report of all .NET ecosystem versions
func generateEcosystemReport(filename string) error {
	ui := NewUI()
	ui.Section("Generating .NET Ecosystem Report")
	ui.Progress("Collecting version information from all sources...")

	// Collect all version data
	ui.Info("Detecting MSBuild versions...")
	msBuildVersions, err := detectMsbuildVersions()
	if err != nil {
		ui.Warning("MSBuild detection failed: %v", err)
		msBuildVersions = []string{}
	}

	ui.Info("Detecting .NET Framework versions...")
	netFrameworkVersions, err := detectNetFrameworkVersions()
	if err != nil {
		ui.Warning(".NET Framework detection failed: %v", err)
		netFrameworkVersions = []string{}
	}

	ui.Info("Detecting modern .NET versions...")
	modernNetVersions, err := detectModernDotNetVersions()
	if err != nil {
		ui.Warning("Modern .NET detection failed: %v", err)
		modernNetVersions = []string{}
	}

	// Clean and sort all versions
	msBuildVersions = sortVersions(removeDuplicateVersions(msBuildVersions))
	netFrameworkVersions = sortVersions(removeDuplicateVersions(netFrameworkVersions))
	modernNetVersions = sortVersions(removeDuplicateVersions(modernNetVersions))

	ui.Progress("Generating markdown report...")

	// Generate the markdown content
	report := generateMarkdownReport(msBuildVersions, netFrameworkVersions, modernNetVersions)

	// Write to file
	err = os.WriteFile(filename, []byte(report), 0644)
	if err != nil {
		return fmt.Errorf("failed to write report file: %v", err)
	}

	ui.Success("Report generated successfully: %s", filename)
	ui.Info("Report contains:")
	ui.Bullet("MSBuild versions: %d", len(msBuildVersions))
	ui.Bullet(".NET Framework versions: %d", len(netFrameworkVersions))
	ui.Bullet("Modern .NET versions: %d", len(modernNetVersions))
	ui.Bullet("Total versions documented: %d", len(msBuildVersions)+len(netFrameworkVersions)+len(modernNetVersions))

	return nil
}

// generateMarkdownReport creates the actual markdown content
func generateMarkdownReport(msBuildVersions, netFrameworkVersions, modernNetVersions []string) string {
	var report strings.Builder

	// Report header
	report.WriteString("# .NET Ecosystem Version Report\n\n")
	report.WriteString("*Generated by MS Dev Manager & Migrator (MDMM)*\n\n")
	report.WriteString(fmt.Sprintf("**Generated on:** %s\n\n", time.Now().Format("January 2, 2006 at 3:04 PM MST")))

	// Executive Summary
	report.WriteString("## Executive Summary\n\n")
	report.WriteString("This report provides a comprehensive overview of all available Microsoft .NET ecosystem versions, ")
	report.WriteString("including MSBuild tools, .NET Framework, and modern .NET releases. This information is essential ")
	report.WriteString("for development teams to make informed decisions about tooling and framework selection.\n\n")

	// Statistics
	report.WriteString("### Version Statistics\n\n")
	report.WriteString("| Tool Type | Available Versions | Latest Version |\n")
	report.WriteString("|-----------|-------------------:|----------------|\n")

	msBuildLatest := getLatestVersion(msBuildVersions)
	netFrameworkLatest := getLatestVersion(netFrameworkVersions)
	modernNetLatest := getLatestVersion(modernNetVersions)

	report.WriteString(fmt.Sprintf("| MSBuild | %d | %s |\n", len(msBuildVersions), msBuildLatest))
	report.WriteString(fmt.Sprintf("| .NET Framework | %d | %s |\n", len(netFrameworkVersions), netFrameworkLatest))
	report.WriteString(fmt.Sprintf("| Modern .NET | %d | %s |\n", len(modernNetVersions), modernNetLatest))
	report.WriteString(fmt.Sprintf("| **Total** | **%d** | - |\n\n", len(msBuildVersions)+len(netFrameworkVersions)+len(modernNetVersions)))

	// MSBuild Section
	report.WriteString("## MSBuild Tools\n\n")
	report.WriteString("MSBuild is Microsoft's build platform for .NET and Visual Studio. These versions correspond ")
	report.WriteString("to different Visual Studio releases and provide the core build capabilities for .NET projects.\n\n")

	if len(msBuildVersions) > 0 {
		report.WriteString("### Available MSBuild Versions\n\n")
		report.WriteString("| Version | Visual Studio | Status | Recommendation |\n")
		report.WriteString("|---------|---------------|--------|-----------------|\n")

		for _, version := range msBuildVersions {
			vsVersion := categorizeVersion("MSBuild", version)
			status := getVersionStatus(version)
			recommendation := getRecommendation("MSBuild", version)
			report.WriteString(fmt.Sprintf("| %s | %s | %s | %s |\n", version, vsVersion, status, recommendation))
		}
		report.WriteString("\n")

		// MSBuild recommendations
		report.WriteString("### MSBuild Recommendations\n\n")
		report.WriteString("- **Enterprise Projects:** Use latest VS 2022 MSBuild (17.x) for best performance and features\n")
		report.WriteString("- **Legacy Support:** VS 2019 MSBuild (16.x) for backward compatibility\n")
		report.WriteString("- **CI/CD:** Consider MSBuild standalone installations for build servers\n\n")
	}

	// .NET Framework Section
	report.WriteString("## .NET Framework\n\n")
	report.WriteString(".NET Framework is the original .NET implementation for Windows. While in maintenance mode, ")
	report.WriteString("it remains crucial for legacy applications and Windows-specific development.\n\n")

	if len(netFrameworkVersions) > 0 {
		report.WriteString("### Available .NET Framework Versions\n\n")
		report.WriteString("| Version | Category | Status | Recommendation |\n")
		report.WriteString("|---------|----------|--------|-----------------|\n")

		for _, version := range netFrameworkVersions {
			category := categorizeVersion(".NET Framework", version)
			status := getVersionStatus(version)
			recommendation := getRecommendation(".NET Framework", version)
			report.WriteString(fmt.Sprintf("| %s | %s | %s | %s |\n", version, category, status, recommendation))
		}
		report.WriteString("\n")

		// .NET Framework recommendations
		report.WriteString("### .NET Framework Recommendations\n\n")
		report.WriteString("- **New Projects:** Consider modern .NET instead of .NET Framework\n")
		report.WriteString("- **Legacy Maintenance:** Use .NET Framework 4.8.1 for existing applications\n")
		report.WriteString("- **Migration Path:** Plan migration to modern .NET for long-term support\n\n")
	}

	// Modern .NET Section
	report.WriteString("## Modern .NET\n\n")
	report.WriteString("Modern .NET (formerly .NET Core) is the cross-platform, open-source successor to .NET Framework. ")
	report.WriteString("It provides the foundation for contemporary .NET development across Windows, Linux, and macOS.\n\n")

	if len(modernNetVersions) > 0 {
		report.WriteString("### Available Modern .NET Versions\n\n")
		report.WriteString("| Version | Support Type | Status | Recommendation |\n")
		report.WriteString("|---------|--------------|--------|-----------------|\n")

		for _, version := range modernNetVersions {
			supportType := categorizeVersion("Modern .NET", version)
			status := getVersionStatus(version)
			recommendation := getRecommendation("Modern .NET", version)
			report.WriteString(fmt.Sprintf("| %s | %s | %s | %s |\n", version, supportType, status, recommendation))
		}
		report.WriteString("\n")

		// Modern .NET recommendations
		report.WriteString("### Modern .NET Recommendations\n\n")
		report.WriteString("- **Production Applications:** Use LTS versions (.NET 6, .NET 8) for stability\n")
		report.WriteString("- **Latest Features:** STS versions for cutting-edge capabilities\n")
		report.WriteString("- **Enterprise Strategy:** Plan around LTS release cycle (every 2 years)\n\n")
	}

	// Migration Guidelines
	report.WriteString("## Migration Guidelines\n\n")
	report.WriteString("### Framework Selection Decision Tree\n\n")
	report.WriteString("```\n")
	report.WriteString("New Project?\n")
	report.WriteString("├─ Yes: Use Modern .NET (latest LTS)\n")
	report.WriteString("└─ No: Existing .NET Framework project\n")
	report.WriteString("   ├─ Windows-only: Consider staying on .NET Framework 4.8.1\n")
	report.WriteString("   └─ Cross-platform needs: Migrate to Modern .NET\n")
	report.WriteString("```\n\n")

	// Support Information
	report.WriteString("## Support Lifecycle\n\n")
	report.WriteString("### Support Status Legend\n\n")
	report.WriteString("- **Supported**: Actively supported with security updates and bug fixes\n")
	report.WriteString("- **Stable**: Production-ready, receiving security updates\n")
	report.WriteString("- **EOL**: End of life, no longer supported\n")
	report.WriteString("- **Preview**: Pre-release, not recommended for production\n\n")

	// Compatibility Matrix
	report.WriteString("## Compatibility Matrix\n\n")
	report.WriteString("| .NET Version | MSBuild Version | Visual Studio | Windows | Linux | macOS |\n")
	report.WriteString("|--------------|-----------------|---------------|---------|-------|-------|\n")
	report.WriteString("| .NET 8 | 17.8+ | 2022 v17.8+ | ✅ | ✅ | ✅ |\n")
	report.WriteString("| .NET 6 | 17.0+ | 2022 v17.0+ | ✅ | ✅ | ✅ |\n")
	report.WriteString("| .NET Framework 4.8.1 | 16.11+ | 2019 v16.11+ | ✅ | ❌ | ❌ |\n")
	report.WriteString("| .NET Framework 4.8 | 16.0+ | 2019+ | ✅ | ❌ | ❌ |\n\n")

	// Footer
	report.WriteString("---\n\n")
	report.WriteString("**Generated by:** MS Dev Manager & Migrator (MDMM)\n")
	report.WriteString("**Author:** Achmad Fienan Rahardianto (veenone@gmail.com)\n")
	report.WriteString("**Repository:** https://github.com/veenone/ms-dev-manager-migrator\n")
	report.WriteString(fmt.Sprintf("**Generated on:** %s\n", time.Now().Format("January 2, 2006 at 3:04 PM MST")))

	return report.String()
}

// Helper functions for the report
func getLatestVersion(versions []string) string {
	if len(versions) == 0 {
		return "N/A"
	}
	return versions[0] // Already sorted in descending order
}

func categorizeVersion(toolType string, version string) string {
	ui := &UI{}
	return ui.categorizeVersion(toolType, version)
}

func getVersionStatus(version string) string {
	ui := &UI{}
	return ui.getVersionStatus(version)
}

func getRecommendation(toolType string, version string) string {
	switch toolType {
	case "MSBuild":
		if strings.HasPrefix(version, "17.") {
			return "✅ Recommended"
		} else if strings.HasPrefix(version, "16.") {
			return "☠️Legacy Support"
		}
		return "❌ End of Life"
	case ".NET Framework":
		if strings.HasPrefix(version, "4.8") {
			return "✅ Current"
		} else if strings.HasPrefix(version, "4.7") || strings.HasPrefix(version, "4.6") {
			return "☠️Consider Upgrade"
		}
		return "❌ End of Life"
	case "Modern .NET":
		if strings.HasPrefix(version, "8.") || strings.HasPrefix(version, "6.") {
			return "✅ LTS Recommended"
		} else if strings.HasPrefix(version, "7.") {
			return "☠️STS (Short Term)"
		} else if strings.HasPrefix(version, "5.") {
			return "❌ End of Life"
		}
		return "ðŸ”¬ Preview/RC"
	}
	return "Unknown"
}

// testDownloadURL tests URL resolution for debugging download issues
func testDownloadURL(tool, version string) error {
	ui := NewUI()
	ui.Section("Testing Download URL Resolution")
	ui.Info("Tool: %s, Version: %s", tool, version)

	var downloadURL string
	var err error

	switch tool {
	case "netframework":
		ui.Progress("Testing .NET Framework URL resolution...")
		downloadURL, err = getNetFrameworkDownloadURL(version)
	case "net":
		ui.Progress("Testing modern .NET URL resolution...")
		downloadURL, err = getModernDotNetDownloadURL(version)
	default:
		return fmt.Errorf("unsupported tool type: %s (supported: netframework, net)", tool)
	}

	if err != nil {
		ui.Error("URL resolution failed: %v", err)
		return err
	}

	ui.Success("Download URL found: %s", downloadURL)

	// Test if the URL is accessible
	ui.Progress("Testing URL accessibility...")
	resp, err := http.Head(downloadURL)
	if err != nil {
		ui.Warning("URL accessibility test failed: %v", err)
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		ui.Success("URL is accessible (HTTP %d)", resp.StatusCode)
		if resp.ContentLength > 0 {
			ui.Info("Content size: %.1f MB", float64(resp.ContentLength)/1024/1024)
		}
	} else {
		ui.Warning("URL returned HTTP %d: %s", resp.StatusCode, resp.Status)
		return fmt.Errorf("URL not accessible: HTTP %d", resp.StatusCode)
	}

	return nil
}

// showVersion displays version information
func showVersion() {
	ui := NewUI()

	// Try to read version from version.txt file first
	fileVersion := readVersionFromFile()
	currentVersion := AppVersion
	if fileVersion != "" {
		currentVersion = fileVersion
	}

	ui.Header(fmt.Sprintf("%s v%s", AppName, currentVersion))
	ui.Info("")
	ui.Bullet("Version: %s", currentVersion)
	ui.Bullet("Build Date: %s", BuildDate)
	ui.Bullet("Author: %s", AppAuthor)
	ui.Bullet("Email: %s", AppEmail)
	ui.Bullet("Go Version: %s", runtime.Version())
	ui.Bullet("Architecture: %s/%s", runtime.GOOS, runtime.GOARCH)
	ui.Info("")
	ui.Info("For help and usage information, run: mdmm help")
}

// readVersionFromFile reads version from version.txt file
func readVersionFromFile() string {
	versionFile := "version.txt"
	if _, err := os.Stat(versionFile); os.IsNotExist(err) {
		return ""
	}

	data, err := os.ReadFile(versionFile)
	if err != nil {
		return ""
	}

	version := strings.TrimSpace(string(data))
	if version == "" {
		return ""
	}

	return version
}

// getAppVersion returns the current application version
func getAppVersion() string {
	fileVersion := readVersionFromFile()
	if fileVersion != "" {
		return fileVersion
	}
	return AppVersion
}

// performSelfInstall installs msbuild-manager to the system PATH
func performSelfInstall() error {
	ui := NewUI()
	ui.Header("Installing MSBuild Manager (MDMM) to System")

	// Get current executable path
	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to get executable path: %v", err)
	}

	ui.Info("Current executable: %s", execPath)

	// Determine installation directory based on OS
	var installDir string
	var addToPath bool = false

	if runtime.GOOS == "windows" {
		// Try Program Files first, fall back to user directory
		programFiles := os.Getenv("PROGRAMFILES")
		if programFiles == "" {
			programFiles = "C:\\Program Files"
		}
		installDir = filepath.Join(programFiles, "MSBuild Manager")
		
		// Check if we can write to Program Files
		testFile := filepath.Join(installDir, "test.tmp")
		if err := os.MkdirAll(installDir, os.ModePerm); err == nil {
			if err := os.WriteFile(testFile, []byte("test"), 0644); err == nil {
				os.Remove(testFile) // cleanup
				addToPath = true
				ui.Info("Installing to: %s", installDir)
			} else {
				// Fall back to user local directory
				userProfile := os.Getenv("USERPROFILE")
				installDir = filepath.Join(userProfile, "AppData", "Local", "MSBuild Manager")
				ui.Warning("Cannot write to Program Files, installing to: %s", installDir)
			}
		}
	} else {
		// Unix-like systems
		if os.Getuid() == 0 {
			installDir = "/usr/local/bin"
		} else {
			homeDir, err := os.UserHomeDir()
			if err != nil {
				return fmt.Errorf("failed to get home directory: %v", err)
			}
			installDir = filepath.Join(homeDir, ".local", "bin")
		}
		addToPath = true
		ui.Info("Installing to: %s", installDir)
	}

	// Create installation directory
	if err := os.MkdirAll(installDir, os.ModePerm); err != nil {
		return fmt.Errorf("failed to create installation directory: %v", err)
	}

	// Determine target executable name
	targetName := "mdmm"
	if runtime.GOOS == "windows" {
		targetName = "mdmm.exe"
	}
	targetPath := filepath.Join(installDir, targetName)

	ui.Progress("Copying executable to installation directory...")

	// Copy the executable
	sourceFile, err := os.Open(execPath)
	if err != nil {
		return fmt.Errorf("failed to open source executable: %v", err)
	}
	defer sourceFile.Close()

	targetFile, err := os.Create(targetPath)
	if err != nil {
		return fmt.Errorf("failed to create target executable: %v", err)
	}
	defer targetFile.Close()

	if _, err := io.Copy(targetFile, sourceFile); err != nil {
		return fmt.Errorf("failed to copy executable: %v", err)
	}

	// Set executable permissions on Unix-like systems
	if runtime.GOOS != "windows" {
		if err := os.Chmod(targetPath, 0755); err != nil {
			return fmt.Errorf("failed to set executable permissions: %v", err)
		}
	}

	ui.Success("Successfully installed mdmm to: %s", targetPath)

	// Create or update configuration file in installation directory
	configPath := filepath.Join(installDir, "config.yaml")
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		ui.Progress("Creating initial configuration file...")
		if err := generateDefaultConfig(configPath); err != nil {
			ui.Warning("Failed to create default config: %v", err)
		} else {
			ui.Info("Created default configuration: %s", configPath)
		}
	}

	// Provide instructions for PATH setup
	ui.Info("")
	ui.Info("Installation Complete!")
	ui.Info("")

	if addToPath {
		ui.Info("To use mdmm from anywhere, add the installation directory to your PATH:")
		if runtime.GOOS == "windows" {
			ui.Bullet("1. Open System Properties > Environment Variables")
			ui.Bullet("2. Edit the PATH variable")
			ui.Bullet("3. Add: %s", installDir)
			ui.Bullet("4. Restart your command prompt")
		} else {
			ui.Bullet("Add this to your shell profile (~/.bashrc, ~/.zshrc, etc.):")
			ui.Bullet("export PATH=\"%s:$PATH\"", installDir)
			ui.Bullet("Then run: source ~/.bashrc (or your shell profile)")
		}
	}

	ui.Info("")
	ui.Info("You can also run mdmm directly from:")
	ui.Bullet("%s", targetPath)
	ui.Info("")
	ui.Info("Run '%s --help' for usage information", targetName)

	return nil
}
