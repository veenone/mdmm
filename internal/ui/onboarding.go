// Package ui provides onboarding and user guidance functionality.
package ui

import (
	"os"
)

// OnboardingManager handles user onboarding and guidance.
type OnboardingManager struct {
	ui *UI
}

// NewOnboardingManager creates a new onboarding manager.
func NewOnboardingManager(ui *UI) *OnboardingManager {
	return &OnboardingManager{ui: ui}
}

// ShowWelcome displays a welcome message for new users.
func (om *OnboardingManager) ShowWelcome() {
	om.ui.Header("Welcome to MS Dev Manager & Migrator (MDMM)")
	
	om.ui.InfoBox("What is MDMM?", []string{
		"🔧 Manages MSBuild, .NET SDK, Framework & modern .NET",
		"📦 Downloads tools from Microsoft or Nexus repository", 
		"🏢 Perfect for enterprise & air-gapped environments",
		"⚡ Ensures consistent build tools across teams",
	})

	om.ui.Section("Getting Started")
	om.ui.CommandSuggestion("1. Set up configuration", "mdmm config --init")
	om.ui.CommandSuggestion("2. Check system status", "mdmm download-status")
	om.ui.CommandSuggestion("3. Discover available tools", "mdmm dotnetdetect")
	om.ui.CommandSuggestion("4. Download your first tool", "mdmm download --tool dotnet --version 8.0.0")

	om.ui.Section("Need Help?")
	om.ui.Bullet("General help: mdmm help")
	om.ui.Bullet("Command-specific help: mdmm <command> --help")
	om.ui.Bullet("System diagnostics: mdmm download-test")
}

// ShowFirstRunGuidance shows guidance for users running the tool for the first time.
func (om *OnboardingManager) ShowFirstRunGuidance() {
	om.ui.Header("First Run Setup")
	
	om.ui.WarningWithAction(
		"No configuration found", 
		"Run 'mdmm config --init' to set up your environment",
	)

	// Detect environment and suggest appropriate setup
	envType := om.detectEnvironment()
	om.ui.Info("Detected environment: %s", envType)

	switch envType {
	case "enterprise":
		om.showEnterpriseGuidance()
	case "developer":
		om.showDeveloperGuidance()
	case "ci-cd":
		om.showCICDGuidance()
	default:
		om.showGeneralGuidance()
	}
}

// ShowConfigurationHelp shows help for configuration management.
func (om *OnboardingManager) ShowConfigurationHelp() {
	om.ui.Section("Configuration Help")
	
	om.ui.InfoBox("Download Modes", []string{
		"auto: Try direct first, fallback to Nexus (recommended)",
		"direct: Download only from Microsoft (requires internet)",
		"nexus: Use only Nexus repository (enterprise/air-gapped)",
	})

	om.ui.InfoBox("Common Scenarios", []string{
		"Individual Developer → Use 'direct' mode",
		"Enterprise Team → Use 'auto' mode with Nexus configured",
		"Air-gapped Environment → Use 'nexus' mode only",
		"CI/CD Pipeline → Use 'auto' mode for reliability",
	})

	om.ui.QuickHelp([]string{
		"mdmm config --init     # Interactive setup wizard",
		"mdmm config --show     # Display current configuration",
		"mdmm config --validate # Check configuration validity",
		"mdmm config --reset    # Reset to defaults",
	})
}

// ShowTroubleshootingHelp shows common troubleshooting steps.
func (om *OnboardingManager) ShowTroubleshootingHelp() {
	om.ui.Header("Troubleshooting Guide")

	om.ui.Section("Common Issues")
	
	om.ui.InfoBox("Download Failures", []string{
		"• Check internet connectivity: mdmm download-test",
		"• Verify Nexus configuration: mdmm config --validate",
		"• Try different download mode: --source direct/nexus",
		"• Check proxy/firewall settings",
	})

	om.ui.InfoBox("Configuration Issues", []string{
		"• Reset config: mdmm config --reset",
		"• Validate settings: mdmm config --validate", 
		"• Check file permissions on config.yaml",
		"• Run setup wizard: mdmm config --init",
	})

	om.ui.InfoBox("Build Problems", []string{
		"• Verify tool installation: mdmm list --tool <type>",
		"• Check project file format (SDK-style vs traditional)",
		"• Ensure correct .NET version is installed",
		"• Review build logs for specific errors",
	})

	om.ui.Section("Diagnostic Commands")
	om.ui.QuickHelp([]string{
		"mdmm version               # Show system information",
		"mdmm download-status       # Check download system health",
		"mdmm download-test         # Test connectivity",
		"mdmm report --format json  # Generate diagnostic report",
	})
}

// ShowUsagePatterns shows common usage patterns and examples.
func (om *OnboardingManager) ShowUsagePatterns() {
	om.ui.Header("Common Usage Patterns")

	om.ui.Section("🏗️ Building Projects")
	om.ui.CommandSuggestion("Build current directory", "mdmm build")
	om.ui.CommandSuggestion("Build specific project", "mdmm build --project MyApp.csproj")
	om.ui.CommandSuggestion("Build solution", "mdmm build --project MySolution.sln")

	om.ui.Section("📦 Managing Tools")
	om.ui.CommandSuggestion("List available versions", "mdmm list --tool dotnet")
	om.ui.CommandSuggestion("Download specific version", "mdmm download --tool dotnet --version 8.0.0")
	om.ui.CommandSuggestion("Install from Nexus only", "mdmm download --tool msbuild --version 17.8 --source nexus")

	om.ui.Section("🔍 Discovery & Detection")
	om.ui.CommandSuggestion("Find MSBuild versions", "mdmm msdetect")
	om.ui.CommandSuggestion("Find .NET Framework versions", "mdmm netdetect")  
	om.ui.CommandSuggestion("Find modern .NET versions", "mdmm dotnetdetect")

	om.ui.Section("📊 Batch Operations")
	om.ui.CommandSuggestion("Preview MSBuild downloads", "mdmm msfetch --filter \"17\\..*\" --dry-run")
	om.ui.CommandSuggestion("Bulk download and upload", "mdmm netfetch --filter \"4\\.[8-9].*\" --upload")
	om.ui.CommandSuggestion("Download latest .NET versions", "mdmm dotnetfetch --filter \"[8-9]\\..*\"")

	om.ui.Section("🏢 Enterprise Operations")
	om.ui.CommandSuggestion("Upload to repository", "mdmm upload --tool dotnet --version 8.0.0 --file dotnet-8.0.0.zip")
	om.ui.CommandSuggestion("Generate ecosystem report", "mdmm report --format json --output ecosystem.json")
	om.ui.CommandSuggestion("Check system status", "mdmm download-status")
}

// Private helper methods

func (om *OnboardingManager) detectEnvironment() string {
	// Simple environment detection based on common indicators
	
	// Check for CI environment variables
	ciVars := []string{"CI", "BUILD_ID", "JENKINS_URL", "GITHUB_ACTIONS", "AZURE_DEVOPS"}
	for _, envVar := range ciVars {
		if os.Getenv(envVar) != "" {
			return "ci-cd"
		}
	}

	// Check for enterprise indicators (domain, network drives, etc.)
	if domain := os.Getenv("USERDOMAIN"); domain != "" && domain != os.Getenv("COMPUTERNAME") {
		return "enterprise"
	}

	// Default to developer environment
	return "developer"
}

func (om *OnboardingManager) showEnterpriseGuidance() {
	om.ui.InfoBox("Enterprise Setup Recommendations", []string{
		"✅ Use 'auto' download mode for reliability",
		"✅ Configure Nexus repository for team sharing", 
		"✅ Set up authentication for repository access",
		"✅ Use stable tool versions for consistency",
		"✅ Consider air-gapped setup if required",
	})

	om.ui.CommandSuggestion("Quick enterprise setup", "mdmm config --init")
	om.ui.Info("Select 'enterprise' template when prompted")
}

func (om *OnboardingManager) showDeveloperGuidance() {
	om.ui.InfoBox("Developer Setup Recommendations", []string{
		"✅ Use 'direct' mode for latest tools",
		"✅ Keep Nexus optional for backup", 
		"✅ Use latest stable versions",
		"✅ Enable internet-based downloads",
	})

	om.ui.CommandSuggestion("Quick developer setup", "mdmm config --init")
	om.ui.Info("Select 'developer' template when prompted")
}

func (om *OnboardingManager) showCICDGuidance() {
	om.ui.InfoBox("CI/CD Setup Recommendations", []string{
		"✅ Use 'auto' mode with short timeouts",
		"✅ Configure reliable fallback sources",
		"✅ Use specific tool versions for reproducibility",
		"✅ Consider caching strategies",
		"✅ Set appropriate retry limits",
	})

	om.ui.CommandSuggestion("Quick CI/CD setup", "mdmm config --init")
	om.ui.Info("Select 'ci-cd' template when prompted")
}

func (om *OnboardingManager) showGeneralGuidance() {
	om.ui.InfoBox("General Setup", []string{
		"🔧 Run configuration wizard for guided setup",
		"📚 Check documentation for detailed information",  
		"🔍 Use detection commands to explore available tools",
		"💡 Start with default settings and adjust as needed",
	})

	om.ui.CommandSuggestion("Start configuration wizard", "mdmm config --init")
}