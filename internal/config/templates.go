// Package config provides configuration templates for different environments.
package config

import "fmt"

// ConfigTemplate represents a configuration template for different environments.
type ConfigTemplate struct {
	Name        string
	Description string
	Config      Config
}

// GetTemplates returns predefined configuration templates for different environments.
func GetTemplates() []ConfigTemplate {
	return []ConfigTemplate{
		{
			Name:        "developer",
			Description: "Individual developer setup with direct downloads preferred",
			Config:      createDeveloperTemplate(),
		},
		{
			Name:        "enterprise",
			Description: "Enterprise setup using Nexus repository",
			Config:      createEnterpriseTemplate(),
		},
		{
			Name:        "air-gapped",
			Description: "Air-gapped environment using only Nexus repository",
			Config:      createAirGappedTemplate(),
		},
		{
			Name:        "ci-cd",
			Description: "CI/CD pipeline optimized configuration",
			Config:      createCiCdTemplate(),
		},
	}
}

// GetTemplateByName returns a specific template by name.
func GetTemplateByName(name string) (*ConfigTemplate, bool) {
	templates := GetTemplates()
	for _, template := range templates {
		if template.Name == name {
			return &template, true
		}
	}
	return nil, false
}

// createDeveloperTemplate creates a configuration optimized for individual developers.
func createDeveloperTemplate() Config {
	cfg := Config{}
	
	// Download configuration - prefer direct downloads
	cfg.Download.Mode = DownloadModeDirect
	cfg.Download.PreferDirect = true
	cfg.Download.RetryCount = 3
	cfg.Download.Timeout = 300
	
	// Nexus configuration (optional)
	cfg.Nexus.Host = "optional-nexus-server.com"
	cfg.Nexus.Repo = "msbuild-tools"
	cfg.Nexus.Username = "developer"
	cfg.Nexus.Password = "changeme"
	
	// Microsoft configuration
	cfg.Microsoft.UserAgent = "MSBuild-Manager/1.2.0 (Developer)"
	cfg.Microsoft.Headers = make(map[string]string)
	cfg.Microsoft.APITimeout = 30
	cfg.Microsoft.MaxFileSize = 2 * 1024 * 1024 * 1024 // 2GB
	
	// Latest tool preferences
	cfg.Msbuild.PreferredVersions = []string{"17.8.0", "17.0.0"}
	cfg.Dotnet.PreferredVersions = []string{"8.0.0", "6.0.0"}
	cfg.NetFramework.PreferredVersions = []string{"4.8.1", "4.8.0"}
	cfg.Net.PreferredVersions = []string{"8.0.0", "9.0.0"}
	
	return cfg
}

// createEnterpriseTemplate creates a configuration for enterprise environments.
func createEnterpriseTemplate() Config {
	cfg := Config{}
	
	// Download configuration - use auto mode with Nexus preference
	cfg.Download.Mode = DownloadModeAuto
	cfg.Download.PreferDirect = false // Prefer Nexus in enterprise
	cfg.Download.RetryCount = 5
	cfg.Download.Timeout = 600 // Longer timeout for enterprise networks
	
	// Nexus configuration (required)
	cfg.Nexus.Host = "nexus.company.com"
	cfg.Nexus.Repo = "msbuild-tools"
	cfg.Nexus.Username = "build-service"
	cfg.Nexus.Password = "secure-password"
	
	// Microsoft configuration
	cfg.Microsoft.UserAgent = "MSBuild-Manager/1.2.0 (Enterprise)"
	cfg.Microsoft.Headers = map[string]string{
		"X-Company": "Enterprise-Build-System",
	}
	cfg.Microsoft.APITimeout = 60 // Longer timeout for enterprise
	cfg.Microsoft.MaxFileSize = 5 * 1024 * 1024 * 1024 // 5GB
	
	// Stable tool preferences
	cfg.Msbuild.PreferredVersions = []string{"17.0.0", "16.11.2"}
	cfg.Dotnet.PreferredVersions = []string{"6.0.0", "8.0.0"}
	cfg.NetFramework.PreferredVersions = []string{"4.8.0", "4.7.2"}
	cfg.Net.PreferredVersions = []string{"6.0.0", "8.0.0"}
	
	return cfg
}

// createAirGappedTemplate creates a configuration for air-gapped environments.
func createAirGappedTemplate() Config {
	cfg := Config{}
	
	// Download configuration - Nexus only
	cfg.Download.Mode = DownloadModeNexus
	cfg.Download.PreferDirect = false
	cfg.Download.RetryCount = 10
	cfg.Download.Timeout = 900 // Longer timeout for slower internal networks
	
	// Nexus configuration (required)
	cfg.Nexus.Host = "internal-nexus.local"
	cfg.Nexus.Repo = "msbuild-tools"
	cfg.Nexus.Username = "airgap-service"
	cfg.Nexus.Password = "internal-password"
	
	// Microsoft configuration (not used but configured)
	cfg.Microsoft.UserAgent = "MSBuild-Manager/1.2.0 (Air-Gapped)"
	cfg.Microsoft.Headers = make(map[string]string)
	cfg.Microsoft.APITimeout = 30
	cfg.Microsoft.MaxFileSize = 2 * 1024 * 1024 * 1024 // 2GB
	
	// Conservative tool preferences
	cfg.Msbuild.PreferredVersions = []string{"16.11.2", "15.9.0"}
	cfg.Dotnet.PreferredVersions = []string{"6.0.0", "3.1.0"}
	cfg.NetFramework.PreferredVersions = []string{"4.8.0", "4.7.2", "4.6.2"}
	cfg.Net.PreferredVersions = []string{"6.0.0"}
	
	return cfg
}

// createCiCdTemplate creates a configuration optimized for CI/CD pipelines.
func createCiCdTemplate() Config {
	cfg := Config{}
	
	// Download configuration - fast and reliable
	cfg.Download.Mode = DownloadModeAuto
	cfg.Download.PreferDirect = true
	cfg.Download.RetryCount = 5
	cfg.Download.Timeout = 180 // Shorter timeout for CI/CD
	
	// Nexus configuration (optional fallback)
	cfg.Nexus.Host = "build-nexus.ci.com"
	cfg.Nexus.Repo = "msbuild-tools"
	cfg.Nexus.Username = "ci-build"
	cfg.Nexus.Password = "ci-password"
	
	// Microsoft configuration
	cfg.Microsoft.UserAgent = "MSBuild-Manager/1.2.0 (CI-CD)"
	cfg.Microsoft.Headers = map[string]string{
		"X-CI-System": "Build-Pipeline",
	}
	cfg.Microsoft.APITimeout = 30
	cfg.Microsoft.MaxFileSize = 3 * 1024 * 1024 * 1024 // 3GB
	
	// CI/CD optimized preferences (stable versions)
	cfg.Msbuild.PreferredVersions = []string{"17.0.0"}
	cfg.Dotnet.PreferredVersions = []string{"8.0.0"}
	cfg.NetFramework.PreferredVersions = []string{"4.8.1"}
	cfg.Net.PreferredVersions = []string{"8.0.0"}
	
	return cfg
}

// ApplyTemplate applies a template to the current configuration.
func ApplyTemplate(templateName string, configPath string) error {
	template, exists := GetTemplateByName(templateName)
	if !exists {
		return fmt.Errorf("template '%s' not found", templateName)
	}
	
	return Save(&template.Config, configPath)
}