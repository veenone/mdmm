// Package config provides interactive configuration wizard functionality.
package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"msbuild-manager/internal/ui"
)

// ConfigWizard handles interactive configuration setup.
type ConfigWizard struct {
	ui     *ui.UI
	reader *bufio.Reader
	config *Config
}

// NewConfigWizard creates a new configuration wizard.
func NewConfigWizard(uiManager *ui.UI) *ConfigWizard {
	return &ConfigWizard{
		ui:     uiManager,
		reader: bufio.NewReader(os.Stdin),
		config: &Config{},
	}
}

// Run starts the interactive configuration wizard.
func (w *ConfigWizard) Run() (*Config, error) {
	w.ui.Header("MDMM Configuration Wizard")
	w.ui.Info("This wizard will guide you through setting up MDMM for your environment.")
	w.ui.Info("Press Enter to use default values shown in [brackets].")
	fmt.Println()

	// Step 1: Environment Type
	if err := w.selectEnvironmentType(); err != nil {
		return nil, err
	}

	// Step 2: Download Configuration
	if err := w.configureDownloadSettings(); err != nil {
		return nil, err
	}

	// Step 3: Nexus Configuration (if needed)
	if w.config.Download.Mode == DownloadModeNexus || w.config.Download.Mode == DownloadModeAuto {
		if err := w.configureNexusSettings(); err != nil {
			return nil, err
		}
	}

	// Step 4: Microsoft Configuration
	if err := w.configureMicrosoftSettings(); err != nil {
		return nil, err
	}

	// Step 5: Tool Preferences
	if err := w.configureToolPreferences(); err != nil {
		return nil, err
	}

	// Step 6: Summary and Confirmation
	if err := w.showSummaryAndConfirm(); err != nil {
		return nil, err
	}

	return w.config, nil
}

// selectEnvironmentType lets the user choose their environment type.
func (w *ConfigWizard) selectEnvironmentType() error {
	w.ui.Section("Environment Type")
	w.ui.Info("What type of environment are you setting up?")
	
	templates := GetTemplates()
	for i, template := range templates {
		fmt.Printf("  %d. %s - %s\n", i+1, strings.Title(template.Name), template.Description)
	}
	fmt.Printf("  %d. Custom - Configure manually\n", len(templates)+1)

	choice, err := w.promptChoice("Select environment type", 1, len(templates)+1, 1)
	if err != nil {
		return err
	}

	if choice <= len(templates) {
		template := templates[choice-1]
		*w.config = template.Config
		w.ui.Success("Using %s template as starting point", template.Name)
	} else {
		w.ui.Info("Starting with custom configuration")
		*w.config = createDefaultConfigTemplate()
	}

	return nil
}

// configureDownloadSettings configures download-related settings.
func (w *ConfigWizard) configureDownloadSettings() error {
	w.ui.Section("Download Configuration")

	// Download mode
	w.ui.Info("Choose download strategy:")
	fmt.Println("  1. Auto - Try direct downloads first, fallback to Nexus")
	fmt.Println("  2. Direct - Download only from Microsoft (requires internet)")
	fmt.Println("  3. Nexus - Use only Nexus repository (enterprise/air-gapped)")

	defaultChoice := 1
	if w.config.Download.Mode == DownloadModeDirect {
		defaultChoice = 2
	} else if w.config.Download.Mode == DownloadModeNexus {
		defaultChoice = 3
	}

	choice, err := w.promptChoice("Download mode", 1, 3, defaultChoice)
	if err != nil {
		return err
	}

	switch choice {
	case 1:
		w.config.Download.Mode = DownloadModeAuto
	case 2:
		w.config.Download.Mode = DownloadModeDirect
	case 3:
		w.config.Download.Mode = DownloadModeNexus
	}

	// Prefer direct in auto mode
	if w.config.Download.Mode == DownloadModeAuto {
		preferDirect, err := w.promptBool("Prefer direct downloads over Nexus", w.config.Download.PreferDirect)
		if err != nil {
			return err
		}
		w.config.Download.PreferDirect = preferDirect
	}

	// Retry count
	retryCount, err := w.promptInt("Number of retry attempts", w.config.Download.RetryCount, 1, 10)
	if err != nil {
		return err
	}
	w.config.Download.RetryCount = retryCount

	// Timeout
	timeout, err := w.promptInt("Download timeout (seconds)", w.config.Download.Timeout, 30, 1800)
	if err != nil {
		return err
	}
	w.config.Download.Timeout = timeout

	return nil
}

// configureNexusSettings configures Nexus repository settings.
func (w *ConfigWizard) configureNexusSettings() error {
	w.ui.Section("Nexus Repository Configuration")

	// Host
	host, err := w.promptString("Nexus host (without protocol)", w.config.Nexus.Host)
	if err != nil {
		return err
	}
	w.config.Nexus.Host = host

	// Repository
	repo, err := w.promptString("Repository name", w.config.Nexus.Repo)
	if err != nil {
		return err
	}
	w.config.Nexus.Repo = repo

	// Username
	username, err := w.promptString("Username", w.config.Nexus.Username)
	if err != nil {
		return err
	}
	w.config.Nexus.Username = username

	// Password (secure prompt would be better)
	password, err := w.promptString("Password", "")
	if err != nil {
		return err
	}
	if password != "" {
		w.config.Nexus.Password = password
	}

	return nil
}

// configureMicrosoftSettings configures Microsoft download settings.
func (w *ConfigWizard) configureMicrosoftSettings() error {
	w.ui.Section("Microsoft Download Configuration")

	// User Agent
	userAgent, err := w.promptString("User Agent", w.config.Microsoft.UserAgent)
	if err != nil {
		return err
	}
	w.config.Microsoft.UserAgent = userAgent

	// API Timeout
	apiTimeout, err := w.promptInt("API timeout (seconds)", w.config.Microsoft.APITimeout, 10, 300)
	if err != nil {
		return err
	}
	w.config.Microsoft.APITimeout = apiTimeout

	// Max file size (in MB for user convenience)
	maxFileSizeMB := w.config.Microsoft.MaxFileSize / (1024 * 1024 * 1024)
	if maxFileSizeMB == 0 {
		maxFileSizeMB = 2
	}
	
	maxFileSizeMBInput, err := w.promptInt("Maximum file size (GB)", int(maxFileSizeMB), 1, 10)
	if err != nil {
		return err
	}
	w.config.Microsoft.MaxFileSize = int64(maxFileSizeMBInput) * 1024 * 1024 * 1024

	return nil
}

// configureToolPreferences configures preferred tool versions.
func (w *ConfigWizard) configureToolPreferences() error {
	w.ui.Section("Tool Version Preferences")

	w.ui.Info("Configure preferred versions for each tool (latest versions recommended)")

	// MSBuild
	msbuildVersions, err := w.promptStringArray("MSBuild preferred versions", w.config.Msbuild.PreferredVersions)
	if err != nil {
		return err
	}
	w.config.Msbuild.PreferredVersions = msbuildVersions

	// .NET Framework
	netfxVersions, err := w.promptStringArray(".NET Framework preferred versions", w.config.NetFramework.PreferredVersions)
	if err != nil {
		return err
	}
	w.config.NetFramework.PreferredVersions = netfxVersions

	// Modern .NET
	netVersions, err := w.promptStringArray("Modern .NET preferred versions", w.config.Net.PreferredVersions)
	if err != nil {
		return err
	}
	w.config.Net.PreferredVersions = netVersions

	return nil
}

// showSummaryAndConfirm shows configuration summary and asks for confirmation.
func (w *ConfigWizard) showSummaryAndConfirm() error {
	w.ui.Header("Configuration Summary")

	w.ui.Section("Download Settings")
	w.ui.Bullet("Mode: %s", w.config.Download.Mode)
	if w.config.Download.Mode == DownloadModeAuto {
		w.ui.Bullet("Prefer Direct: %t", w.config.Download.PreferDirect)
	}
	w.ui.Bullet("Retry Count: %d", w.config.Download.RetryCount)
	w.ui.Bullet("Timeout: %d seconds", w.config.Download.Timeout)

	if w.config.Download.Mode != DownloadModeDirect {
		w.ui.Section("Nexus Repository")
		w.ui.Bullet("Host: %s", w.config.Nexus.Host)
		w.ui.Bullet("Repository: %s", w.config.Nexus.Repo)
		w.ui.Bullet("Username: %s", w.config.Nexus.Username)
	}

	w.ui.Section("Tool Preferences")
	w.ui.Bullet("MSBuild: %v", w.config.Msbuild.PreferredVersions)
	w.ui.Bullet(".NET Framework: %v", w.config.NetFramework.PreferredVersions)
	w.ui.Bullet("Modern .NET: %v", w.config.Net.PreferredVersions)

	confirmed, err := w.promptBool("Save this configuration", true)
	if err != nil {
		return err
	}

	if !confirmed {
		return fmt.Errorf("configuration cancelled by user")
	}

	return nil
}

// Helper methods for prompting user input

func (w *ConfigWizard) promptString(prompt, defaultValue string) (string, error) {
	if defaultValue != "" {
		fmt.Printf("%s [%s]: ", prompt, defaultValue)
	} else {
		fmt.Printf("%s: ", prompt)
	}

	input, err := w.reader.ReadString('\n')
	if err != nil {
		return "", err
	}

	input = strings.TrimSpace(input)
	if input == "" {
		return defaultValue, nil
	}

	return input, nil
}

func (w *ConfigWizard) promptInt(prompt string, defaultValue, min, max int) (int, error) {
	for {
		fmt.Printf("%s [%d]: ", prompt, defaultValue)

		input, err := w.reader.ReadString('\n')
		if err != nil {
			return 0, err
		}

		input = strings.TrimSpace(input)
		if input == "" {
			return defaultValue, nil
		}

		value, err := strconv.Atoi(input)
		if err != nil {
			w.ui.Warning("Please enter a valid number")
			continue
		}

		if value < min || value > max {
			w.ui.Warning("Please enter a number between %d and %d", min, max)
			continue
		}

		return value, nil
	}
}

func (w *ConfigWizard) promptBool(prompt string, defaultValue bool) (bool, error) {
	defaultStr := "n"
	if defaultValue {
		defaultStr = "y"
	}

	fmt.Printf("%s (y/n) [%s]: ", prompt, defaultStr)

	input, err := w.reader.ReadString('\n')
	if err != nil {
		return false, err
	}

	input = strings.TrimSpace(strings.ToLower(input))
	if input == "" {
		return defaultValue, nil
	}

	return input == "y" || input == "yes", nil
}

func (w *ConfigWizard) promptChoice(prompt string, min, max, defaultValue int) (int, error) {
	for {
		fmt.Printf("%s [%d]: ", prompt, defaultValue)

		input, err := w.reader.ReadString('\n')
		if err != nil {
			return 0, err
		}

		input = strings.TrimSpace(input)
		if input == "" {
			return defaultValue, nil
		}

		choice, err := strconv.Atoi(input)
		if err != nil {
			w.ui.Warning("Please enter a valid number")
			continue
		}

		if choice < min || choice > max {
			w.ui.Warning("Please choose between %d and %d", min, max)
			continue
		}

		return choice, nil
	}
}

func (w *ConfigWizard) promptStringArray(prompt string, defaultValues []string) ([]string, error) {
	defaultStr := strings.Join(defaultValues, ", ")
	fmt.Printf("%s (comma-separated) [%s]: ", prompt, defaultStr)

	input, err := w.reader.ReadString('\n')
	if err != nil {
		return nil, err
	}

	input = strings.TrimSpace(input)
	if input == "" {
		return defaultValues, nil
	}

	// Split by comma and trim whitespace
	values := make([]string, 0)
	for _, val := range strings.Split(input, ",") {
		val = strings.TrimSpace(val)
		if val != "" {
			values = append(values, val)
		}
	}

	return values, nil
}

// createDefaultConfigTemplate creates a basic default configuration.
func createDefaultConfigTemplate() Config {
	cfg := Config{}
	
	// Download configuration
	cfg.Download.Mode = DownloadModeAuto
	cfg.Download.PreferDirect = true
	cfg.Download.RetryCount = 3
	cfg.Download.Timeout = 300
	
	// Nexus configuration (placeholder values)
	cfg.Nexus.Host = "your-nexus-server.com"
	cfg.Nexus.Repo = "msbuild-tools"
	cfg.Nexus.Username = "your-username"
	cfg.Nexus.Password = "your-password"
	
	// Microsoft configuration
	cfg.Microsoft.UserAgent = "MSBuild-Manager/1.2.0"
	cfg.Microsoft.Headers = make(map[string]string)
	cfg.Microsoft.APITimeout = 30
	cfg.Microsoft.MaxFileSize = 2 * 1024 * 1024 * 1024 // 2GB
	
	// Tool preferences
	cfg.Msbuild.PreferredVersions = []string{"17.0.0", "16.11.2"}
	cfg.Dotnet.PreferredVersions = []string{"8.0.0", "6.0.0"}
	cfg.NetFramework.PreferredVersions = []string{"4.8.1", "4.8.0"}
	cfg.Net.PreferredVersions = []string{"8.0.0", "6.0.0"}
	
	return cfg
}