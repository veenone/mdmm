// Package config provides configuration management for the MSBuild Manager tool.
package config

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// DownloadMode represents the download strategy mode.
type DownloadMode string

const (
	// DownloadModeNexus uses Nexus repository for downloads
	DownloadModeNexus DownloadMode = "nexus"
	// DownloadModeDirect uses direct Microsoft downloads
	DownloadModeDirect DownloadMode = "direct"
	// DownloadModeAuto tries direct first, then falls back to Nexus
	DownloadModeAuto DownloadMode = "auto"
)

// Config represents the application configuration structure.
type Config struct {
	Download struct {
		Mode         DownloadMode `yaml:"mode"`          // Download strategy: "nexus", "direct", "auto"
		PreferDirect bool         `yaml:"prefer_direct"` // Prefer direct downloads when using auto mode
		RetryCount   int          `yaml:"retry_count"`   // Number of retry attempts
		Timeout      int          `yaml:"timeout"`       // Timeout in seconds
	} `yaml:"download"`
	Nexus struct {
		Host     string `yaml:"host"`
		Repo     string `yaml:"repo"`
		Username string `yaml:"username"`
		Password string `yaml:"password"`
	} `yaml:"nexus"`
	Microsoft struct {
		UserAgent    string            `yaml:"user_agent"`    // User agent for Microsoft downloads
		Headers      map[string]string `yaml:"headers"`       // Additional headers for Microsoft API
		APITimeout   int               `yaml:"api_timeout"`   // API request timeout in seconds
		MaxFileSize  int64             `yaml:"max_file_size"` // Maximum file size in bytes
	} `yaml:"microsoft"`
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

// LoadOrCreate loads configuration from the specified path, creating a default one if it doesn't exist.
func LoadOrCreate(path string) (*Config, error) {
	ensureConfig(path)
	return Load(path)
}

// Load loads configuration from the specified path.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	if err := Validate(&cfg); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return &cfg, nil
}

// Save saves the configuration to the specified path.
func Save(cfg *Config, path string) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// Validate validates the configuration values.
func Validate(cfg *Config) error {
	// Validate download mode
	switch cfg.Download.Mode {
	case DownloadModeNexus, DownloadModeDirect, DownloadModeAuto:
		// Valid modes
	case "":
		cfg.Download.Mode = DownloadModeAuto // Default to auto mode
	default:
		return fmt.Errorf("invalid download mode: %s (must be 'nexus', 'direct', or 'auto')", cfg.Download.Mode)
	}

	// Set default values for download config
	if cfg.Download.RetryCount == 0 {
		cfg.Download.RetryCount = 3
	}
	if cfg.Download.Timeout == 0 {
		cfg.Download.Timeout = 300 // 5 minutes
	}

	// Set default values for Microsoft config
	if cfg.Microsoft.UserAgent == "" {
		cfg.Microsoft.UserAgent = "MSBuild-Manager/1.2.0"
	}
	if cfg.Microsoft.APITimeout == 0 {
		cfg.Microsoft.APITimeout = 30
	}
	if cfg.Microsoft.MaxFileSize == 0 {
		cfg.Microsoft.MaxFileSize = 2 * 1024 * 1024 * 1024 // 2GB
	}

	// Only validate Nexus if it's being used
	if cfg.Download.Mode == DownloadModeNexus || cfg.Download.Mode == DownloadModeAuto {
		if err := validateNexusConfig(cfg); err != nil {
			// If auto mode and Nexus validation fails, only warn
			if cfg.Download.Mode == DownloadModeAuto {
				fmt.Printf("Warning: Nexus configuration invalid, will use direct downloads only: %v\n", err)
			} else {
				return fmt.Errorf("nexus configuration invalid: %w", err)
			}
		}
	}

	return nil
}

// validateNexusConfig validates Nexus-specific configuration.
func validateNexusConfig(cfg *Config) error {
	if cfg.Nexus.Host == "" {
		return fmt.Errorf("nexus host is required")
	}
	if cfg.Nexus.Repo == "" {
		return fmt.Errorf("nexus repository is required")
	}
	if cfg.Nexus.Username == "" {
		return fmt.Errorf("nexus username is required")
	}
	if cfg.Nexus.Password == "" {
		return fmt.Errorf("nexus password is required")
	}

	// Test connectivity to Nexus
	client := &http.Client{Timeout: 10 * time.Second}
	url := fmt.Sprintf("https://%s/service/rest/v1/repositories", cfg.Nexus.Host)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.SetBasicAuth(cfg.Nexus.Username, cfg.Nexus.Password)

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to connect to nexus: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("nexus authentication failed: status %d", resp.StatusCode)
	}

	return nil
}

// ensureConfig creates a default configuration file if it doesn't exist.
func ensureConfig(path string) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		generateDefaultConfig(path)
	}
}

// generateDefaultConfig creates a default configuration file.
func generateDefaultConfig(path string) error {
	defaultConfig := Config{}
	
	// Download configuration
	defaultConfig.Download.Mode = DownloadModeAuto
	defaultConfig.Download.PreferDirect = true
	defaultConfig.Download.RetryCount = 3
	defaultConfig.Download.Timeout = 300
	
	// Nexus configuration
	defaultConfig.Nexus.Host = "your-nexus-server.com"
	defaultConfig.Nexus.Repo = "msbuild-tools"
	defaultConfig.Nexus.Username = "your-username"
	defaultConfig.Nexus.Password = "your-password"
	
	// Microsoft configuration
	defaultConfig.Microsoft.UserAgent = "MSBuild-Manager/1.2.0"
	defaultConfig.Microsoft.Headers = make(map[string]string)
	defaultConfig.Microsoft.APITimeout = 30
	defaultConfig.Microsoft.MaxFileSize = 2 * 1024 * 1024 * 1024 // 2GB
	
	// Tool preferences
	defaultConfig.Msbuild.PreferredVersions = []string{"17.0.0", "16.11.2"}
	defaultConfig.Dotnet.PreferredVersions = []string{"8.0.0", "6.0.0"}
	defaultConfig.NetFramework.PreferredVersions = []string{"4.8.1", "4.8.0"}
	defaultConfig.Net.PreferredVersions = []string{"8.0.0", "6.0.0"}

	return Save(&defaultConfig, path)
}