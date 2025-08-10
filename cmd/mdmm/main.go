package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"

	"msbuild-manager/internal/commands"
	"msbuild-manager/internal/config"
	"msbuild-manager/internal/ui"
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

func main() {
	uiManager := ui.NewUI()

	if len(os.Args) < 2 {
		// Show onboarding for first-time users
		if !configExists() {
			onboarding := ui.NewOnboardingManager(uiManager)
			onboarding.ShowWelcome()
			fmt.Println()
			onboarding.ShowFirstRunGuidance()
			os.Exit(1)
		}
		usage()
		os.Exit(1)
	}

	cmd := os.Args[1]

	// Handle version and help commands first
	switch cmd {
	case "version", "--version", "-v":
		showVersion()
		return
	case "help", "--help", "-h":
		if len(os.Args) > 2 {
			// Show specific command help
			showCommandHelp(os.Args[2])
		} else {
			usage()
		}
		return
	}

	// Handle commands that don't require configuration
	switch cmd {
	case "config":
		handleConfigCommand(uiManager)
		return

	case "msdetect":
		if err := commands.HandleMSDetect(uiManager); err != nil {
			uiManager.Error("Detection failed: %v", err)
			os.Exit(1)
		}
		return

	case "netdetect":
		if err := commands.HandleNetDetect(uiManager); err != nil {
			uiManager.Error("Detection failed: %v", err)
			os.Exit(1)
		}
		return

	case "dotnetdetect":
		if err := commands.HandleDotNetDetect(uiManager); err != nil {
			uiManager.Error("Detection failed: %v", err)
			os.Exit(1)
		}
		return

	case "report":
		f := flag.NewFlagSet("report", flag.ExitOnError)
		outputFlag := f.String("output", ".net-ecosystem-report.md", "Output filename for the report")
		formatFlag := f.String("format", "markdown", "Report format: markdown, json, yaml")
		f.Parse(os.Args[2:])

		if err := commands.HandleReportWithFormat(uiManager, *outputFlag, *formatFlag); err != nil {
			uiManager.Error("Report generation failed: %v", err)
			os.Exit(1)
		}
		return

	case "testurl":
		f := flag.NewFlagSet("testurl", flag.ExitOnError)
		toolFlag := f.String("tool", "", "Tool type (netframework|net)")
		versionFlag := f.String("version", "", "Version to test")
		f.Parse(os.Args[2:])

		if *toolFlag == "" || *versionFlag == "" {
			uiManager.Error("Both --tool and --version are required for testurl command")
			showCommandHelp("testurl")
			os.Exit(1)
		}

		if err := commands.HandleTestURL(uiManager, *toolFlag, *versionFlag); err != nil {
			uiManager.Error("URL test failed: %v", err)
			os.Exit(1)
		}
		return

	case "self-install", "setup":
		if err := commands.HandleSelfInstall(uiManager); err != nil {
			uiManager.Error("Self-installation failed: %v", err)
			os.Exit(1)
		}
		return

	case "migrate":
		if err := commands.HandleMigrate(uiManager); err != nil {
			uiManager.Error("Migration failed: %v", err)
			os.Exit(1)
		}
		return

	case "cleanup":
		f := flag.NewFlagSet("cleanup", flag.ExitOnError)
		forceFlag := f.Bool("force", false, "Force cleanup without confirmation")
		f.Parse(os.Args[2:])

		if err := commands.HandleCleanup(uiManager, *forceFlag); err != nil {
			uiManager.Error("Cleanup failed: %v", err)
			os.Exit(1)
		}
		return
	}

	// For all other commands, load and validate configuration
	const configPath = "config.yaml"
	cfg, err := config.LoadOrCreate(configPath)
	if err != nil {
		uiManager.ErrorWithSuggestion(
			"Failed to load configuration: %v", 
			"Run 'mdmm config --init' to create a new configuration",
			err,
		)
		os.Exit(1)
	}

	uiManager.Progress("Config loaded successfully, processing command: %s", cmd)

	switch cmd {
	case "build":
		f := flag.NewFlagSet("build", flag.ExitOnError)
		project := f.String("project", ".", "Path to .csproj or .sln")
		f.Parse(os.Args[2:])
		
		if err := commands.HandleBuild(uiManager, cfg, *project); err != nil {
			uiManager.Error("Build failed: %v", err)
			os.Exit(1)
		}

	case "download":
		f := flag.NewFlagSet("download", flag.ExitOnError)
		tool := f.String("tool", "", "'dotnet', 'msbuild', 'netframework', or 'net'")
		version := f.String("version", "", "Version to download")
		source := f.String("source", "auto", "Download source: auto (default), direct, nexus")
		f.Parse(os.Args[2:])

		if err := validateToolVersionSource(*tool, *version, *source, uiManager); err != nil {
			showCommandHelp("download")
			os.Exit(1)
		}

		if err := commands.HandleDownloadWithSource(uiManager, cfg, *tool, *version, *source); err != nil {
			uiManager.Error("Download failed: %v", err)
			os.Exit(1)
		}

	case "install":
		f := flag.NewFlagSet("install", flag.ExitOnError)
		tool := f.String("tool", "", "'dotnet', 'msbuild', 'netframework', or 'net'")
		version := f.String("version", "", "Version to install")
		source := f.String("source", "auto", "Download source: auto (default), direct, nexus")
		f.Parse(os.Args[2:])

		if err := validateToolVersionSource(*tool, *version, *source, uiManager); err != nil {
			showCommandHelp("install")
			os.Exit(1)
		}

		if err := commands.HandleInstallWithSource(uiManager, cfg, *tool, *version, *source); err != nil {
			uiManager.Error("Install failed: %v", err)
			os.Exit(1)
		}

	case "upload":
		f := flag.NewFlagSet("upload", flag.ExitOnError)
		tool := f.String("tool", "", "'dotnet', 'msbuild', 'netframework', or 'net'")
		version := f.String("version", "", "Version to upload")
		file := f.String("file", "", "Path to zip file to upload")
		f.Parse(os.Args[2:])

		if err := validateToolVersion(*tool, *version, uiManager); err != nil {
			os.Exit(1)
		}
		if *file == "" {
			uiManager.Error("--file flag is required")
			os.Exit(1)
		}

		if err := commands.HandleUpload(uiManager, cfg, *tool, *version, *file); err != nil {
			uiManager.Error("Upload failed: %v", err)
			os.Exit(1)
		}

	case "list":
		f := flag.NewFlagSet("list", flag.ExitOnError)
		tool := f.String("tool", "", "'dotnet', 'msbuild', 'netframework', or 'net'")
		source := f.String("source", "auto", "List from source: auto (default), direct, nexus, all")
		f.Parse(os.Args[2:])

		if *tool == "" {
			uiManager.Error("--tool flag is required (must be 'dotnet', 'msbuild', 'netframework', or 'net')")
			showCommandHelp("list")
			os.Exit(1)
		}
		if *tool != "dotnet" && *tool != "msbuild" && *tool != "netframework" && *tool != "net" {
			uiManager.Error("--tool must be either 'dotnet', 'msbuild', 'netframework', or 'net', got: %s", *tool)
			showCommandHelp("list")
			os.Exit(1)
		}

		if err := commands.HandleListWithSource(uiManager, cfg, *tool, *source); err != nil {
			uiManager.Error("List failed: %v", err)
			os.Exit(1)
		}

	case "msfetch":
		f := flag.NewFlagSet("msfetch", flag.ExitOnError)
		filter := f.String("filter", "", "Regex filter for versions (optional)")
		uploadToRepo := f.Bool("upload", false, "Upload to Nexus repository after downloading")
		dryRun := f.Bool("dry-run", false, "Show what would be downloaded without downloading")
		f.Parse(os.Args[2:])

		if err := commands.HandleMSFetchWithOptions(uiManager, cfg, *filter, *uploadToRepo, *dryRun); err != nil {
			uiManager.Error("MSBuild fetch failed: %v", err)
			os.Exit(1)
		}

	case "netfetch":
		f := flag.NewFlagSet("netfetch", flag.ExitOnError)
		filter := f.String("filter", "", "Regex filter for versions (optional)")
		uploadToRepo := f.Bool("upload", false, "Upload to Nexus repository after downloading")
		dryRun := f.Bool("dry-run", false, "Show what would be downloaded without downloading")
		f.Parse(os.Args[2:])

		if err := commands.HandleNetFetchWithOptions(uiManager, cfg, *filter, *uploadToRepo, *dryRun); err != nil {
			uiManager.Error(".NET Framework fetch failed: %v", err)
			os.Exit(1)
		}

	case "dotnetfetch":
		f := flag.NewFlagSet("dotnetfetch", flag.ExitOnError)
		filter := f.String("filter", "", "Regex filter for versions (optional)")
		uploadToRepo := f.Bool("upload", false, "Upload to Nexus repository after downloading")
		dryRun := f.Bool("dry-run", false, "Show what would be downloaded without downloading")
		f.Parse(os.Args[2:])

		if err := commands.HandleDotNetFetchWithOptions(uiManager, cfg, *filter, *uploadToRepo, *dryRun); err != nil {
			uiManager.Error("Modern .NET fetch failed: %v", err)
			os.Exit(1)
		}

	case "download-status":
		if err := commands.HandleDownloadStatus(uiManager, cfg); err != nil {
			uiManager.Error("Download status failed: %v", err)
			os.Exit(1)
		}

	case "download-test":
		if err := commands.HandleDownloadTest(uiManager, cfg); err != nil {
			uiManager.Error("Download test failed: %v", err)
			os.Exit(1)
		}

	default:
		uiManager.Error("Unknown command: %s", cmd)
		usage()
		os.Exit(1)
	}
}

func validateToolVersion(tool, version string, uiManager *ui.UI) error {
	return validateToolVersionSource(tool, version, "auto", uiManager)
}

func validateToolVersionSource(tool, version, source string, uiManager *ui.UI) error {
	if tool == "" {
		uiManager.Error("--tool flag is required (must be 'dotnet', 'msbuild', 'netframework', or 'net')")
		return fmt.Errorf("tool flag required")
	}
	if tool != "dotnet" && tool != "msbuild" && tool != "netframework" && tool != "net" {
		uiManager.Error("--tool must be either 'dotnet', 'msbuild', 'netframework', or 'net', got: %s", tool)
		return fmt.Errorf("invalid tool: %s", tool)
	}
	if version == "" {
		uiManager.Error("--version flag is required")
		return fmt.Errorf("version flag required")
	}
	if source != "" && source != "auto" && source != "direct" && source != "nexus" && source != "all" {
		uiManager.Error("--source must be 'auto', 'direct', 'nexus', or 'all', got: %s", source)
		return fmt.Errorf("invalid source: %s", source)
	}
	return nil
}

func usage() {
	fmt.Printf(`%s v%s - %s
Author: %s <%s>
Build Date: %s

Usage: %s <command> [options]

🔧 TOOL MANAGEMENT
  build                     Build a .NET project or solution
    --project <path>        Path to .csproj or .sln file (default: current directory)

  download                  Download and install a tool version (auto-detects source)
    --tool <name>           Tool type: dotnet, msbuild, netframework, net
    --version <version>     Version to download
    --source <mode>         Download source: auto (default), direct, nexus

  install                   Install a tool version (alias for download)
    --tool <name>           Tool type: dotnet, msbuild, netframework, net
    --version <version>     Version to install
    --source <mode>         Download source: auto (default), direct, nexus

  list                      List available versions from configured sources
    --tool <name>           Tool type: dotnet, msbuild, netframework, net
    --source <mode>         List from: auto (default), direct, nexus, all

🌐 MICROSOFT INTEGRATION (Direct Downloads)
  msdetect                  🔍 Detect available MSBuild versions from Microsoft
  netdetect                 🔍 Detect available .NET Framework versions from Microsoft  
  dotnetdetect              🔍 Detect available modern .NET versions from Microsoft

  msfetch                   📦 Batch download MSBuild versions
    --filter <regex>        Optional regex filter for versions (e.g., "17\\..*")
    --upload                Upload to Nexus repository after downloading
    --dry-run               Show what would be downloaded without downloading

  netfetch                  📦 Batch download .NET Framework versions
    --filter <regex>        Optional regex filter for versions (e.g., "4\\.[8-9].*")
    --upload                Upload to Nexus repository after downloading
    --dry-run               Show what would be downloaded without downloading

  dotnetfetch               📦 Batch download modern .NET versions
    --filter <regex>        Optional regex filter for versions (e.g., "[6-9]\\..*")
    --upload                Upload to Nexus repository after downloading
    --dry-run               Show what would be downloaded without downloading

🏢 NEXUS REPOSITORY
  upload                    Upload a tool package to Nexus repository
    --tool <name>           Tool type: dotnet, msbuild, netframework, net
    --version <version>     Version to upload
    --file <path>           Path to zip file to upload

📊 SYSTEM & DIAGNOSTICS
  config                    🔧 Configure MDMM settings (interactive setup)
    --init                  Initialize configuration with wizard
    --reset                 Reset to default configuration
    --validate              Validate current configuration
    --show                  Display current configuration

  download-status           Show download system status and available strategies
  download-test             Test connectivity to all configured download sources
  
  report                    Generate comprehensive .NET ecosystem report
    --output <file>         Output filename (default: .net-ecosystem-report.md)
    --format <type>         Report format: markdown (default), json, yaml

  testurl                   Test download URLs for specific tool versions
    --tool <name>           Tool type: netframework, net
    --version <version>     Version to test

⚙️  SETUP & MAINTENANCE
  self-install, setup       🔧 Install MDMM to system PATH
  migrate                   🔄 Migrate configuration from previous versions
  cleanup                   🧹 Clean up old downloads and temporary files
    --force                 Force cleanup without confirmation
  
  version, --version, -v    Show detailed version information
  help, --help, -h          Show this help message
  <command> --help          Show help for specific command

💡 QUICK START EXAMPLES:
  %s config --init                    # Interactive setup wizard
  %s build --project ./MyApp.csproj   # Build a specific project
  %s download --tool dotnet --version 8.0.0  # Download .NET 8.0
  %s list --tool msbuild --source all        # List from all sources
  %s msfetch --filter "17\\..*" --dry-run     # Preview MSBuild 17.x downloads
  %s dotnetdetect                     # Discover available .NET versions
  %s download-status                  # Check system health
  %s report --format json            # Generate JSON ecosystem report

🔧 CONFIGURATION MODES:
  • auto (default): Try direct downloads first, fallback to Nexus
  • direct: Download directly from Microsoft (requires internet)
  • nexus: Use only Nexus repository (enterprise/air-gapped)

📁 Configuration file: config.yaml (auto-generated on first run)
   Use 'mdmm config --init' for guided setup
`, AppName, AppVersion, AppCallback, AppAuthor, AppEmail, BuildDate, 
   os.Args[0], os.Args[0], os.Args[0], os.Args[0], os.Args[0], os.Args[0], os.Args[0], os.Args[0], os.Args[0])
}

func showVersion() {
	uiManager := ui.NewUI()
	
	uiManager.Header(fmt.Sprintf("%s v%s", AppName, getAppVersion()))
	
	uiManager.Section("Build Information")
	uiManager.Bullet("Version: %s", getAppVersion())
	uiManager.Bullet("Build Date: %s", BuildDate)
	uiManager.Bullet("Author: %s <%s>", AppAuthor, AppEmail)
	
	uiManager.Section("System Information")
	uiManager.Bullet("OS: %s", getOSInfo())
	uiManager.Bullet("Architecture: %s", getArchInfo())
	uiManager.Bullet("Go Version: %s", getGoVersion())
	
	uiManager.Section("Configuration")
	if configExists() {
		cfg, err := config.Load("config.yaml")
		if err != nil {
			uiManager.Bullet("Config Status: ❌ Invalid (%v)", err)
		} else {
			uiManager.Bullet("Config Status: ✅ Valid")
			uiManager.Bullet("Download Mode: %s", cfg.Download.Mode)
			uiManager.Bullet("Nexus Host: %s", maskSensitiveInfo(cfg.Nexus.Host))
		}
	} else {
		uiManager.Bullet("Config Status: ❌ Not found (run 'mdmm config --init')")
	}
	
	uiManager.Section("Environment")
	uiManager.Bullet("Working Directory: %s", getCurrentDir())
	uiManager.Bullet("Tools Directory: %s", getToolsDir())
	uiManager.Bullet("Internet Access: %s", checkInternetAccess())
}

func getAppVersion() string {
	// Try to read version from file first
	if version := readVersionFromFile(); version != "" {
		return version
	}
	return AppVersion
}

func readVersionFromFile() string {
	data, err := os.ReadFile("version.txt")
	if err != nil {
		return ""
	}
	return string(data)
}

// handleConfigCommand handles the config command with its various subcommands
func handleConfigCommand(uiManager *ui.UI) {
	if len(os.Args) < 3 {
		// Show current configuration
		showCurrentConfig(uiManager)
		return
	}

	subcommand := os.Args[2]
	switch subcommand {
	case "--init":
		runConfigWizard(uiManager)
	case "--reset":
		resetConfig(uiManager)
	case "--validate":
		validateConfig(uiManager)
	case "--show":
		showCurrentConfig(uiManager)
	default:
		uiManager.Error("Unknown config subcommand: %s", subcommand)
		showCommandHelp("config")
		os.Exit(1)
	}
}

// showCommandHelp shows help for a specific command
func showCommandHelp(command string) {
	switch command {
	case "config":
		fmt.Printf(`
config - Configure MDMM settings

Usage: mdmm config [option]

Options:
  --init      Run interactive configuration wizard
  --reset     Reset to default configuration  
  --validate  Validate current configuration
  --show      Display current configuration (default)

Examples:
  mdmm config              # Show current config
  mdmm config --init       # Run setup wizard
  mdmm config --validate   # Check config validity
`)

	case "download":
		fmt.Printf(`
download - Download and install a tool version

Usage: mdmm download --tool <type> --version <version> [--source <mode>]

Options:
  --tool      Tool type: dotnet, msbuild, netframework, net
  --version   Version to download
  --source    Download source: auto (default), direct, nexus

Examples:
  mdmm download --tool dotnet --version 8.0.0
  mdmm download --tool msbuild --version 17.8.0 --source direct
`)

	case "list":
		fmt.Printf(`
list - List available versions from configured sources

Usage: mdmm list --tool <type> [--source <mode>]

Options:
  --tool      Tool type: dotnet, msbuild, netframework, net
  --source    List from: auto (default), direct, nexus, all

Examples:
  mdmm list --tool dotnet
  mdmm list --tool msbuild --source all
`)

	case "testurl":
		fmt.Printf(`
testurl - Test download URLs for specific tool versions

Usage: mdmm testurl --tool <type> --version <version>

Options:
  --tool      Tool type: netframework, net
  --version   Version to test

Examples:
  mdmm testurl --tool net --version 8.0.0
  mdmm testurl --tool netframework --version 4.8.1
`)

	case "msfetch":
		fmt.Printf(`
msfetch - Batch download MSBuild versions from Microsoft

Usage: mdmm msfetch [--filter <regex>] [--upload] [--dry-run]

Options:
  --filter    Regex pattern to filter versions (e.g., "17\\..*")
  --upload    Upload downloaded packages to Nexus repository
  --dry-run   Show what would be downloaded without actually downloading

Examples:
  mdmm msfetch                           # Download all available MSBuild versions
  mdmm msfetch --filter "17\\..*"        # Download only MSBuild 17.x versions
  mdmm msfetch --dry-run                 # Preview what would be downloaded
  mdmm msfetch --filter "17\\.[8-9].*" --upload  # Download 17.8+ and upload to Nexus
`)

	case "netfetch":
		fmt.Printf(`
netfetch - Batch download .NET Framework versions from Microsoft

Usage: mdmm netfetch [--filter <regex>] [--upload] [--dry-run]

Options:
  --filter    Regex pattern to filter versions (e.g., "4\\.[8-9].*")
  --upload    Upload downloaded packages to Nexus repository  
  --dry-run   Show what would be downloaded without actually downloading

Examples:
  mdmm netfetch                          # Download all available .NET Framework versions
  mdmm netfetch --filter "4\\.[8-9].*"   # Download only 4.8+ versions
  mdmm netfetch --dry-run                # Preview what would be downloaded
`)

	case "dotnetfetch":
		fmt.Printf(`
dotnetfetch - Batch download modern .NET versions from Microsoft

Usage: mdmm dotnetfetch [--filter <regex>] [--upload] [--dry-run]

Options:
  --filter    Regex pattern to filter versions (e.g., "[6-9]\\..*")
  --upload    Upload downloaded packages to Nexus repository
  --dry-run   Show what would be downloaded without actually downloading

Examples:
  mdmm dotnetfetch                       # Download all available modern .NET versions
  mdmm dotnetfetch --filter "[8-9]\\..*" # Download only .NET 8.0+ versions  
  mdmm dotnetfetch --dry-run             # Preview what would be downloaded
`)

	case "build":
		fmt.Printf(`
build - Build a .NET project or solution

Usage: mdmm build [--project <path>]

Options:
  --project   Path to .csproj, .sln, or directory (default: current directory)

The build command automatically:
  • Detects project type (SDK-style vs traditional)
  • Uses appropriate build tool (dotnet CLI vs MSBuild)
  • Downloads required tools if not locally available
  • Builds with Release configuration

Examples:
  mdmm build                             # Build current directory
  mdmm build --project MyApp.csproj      # Build specific project
  mdmm build --project MySolution.sln    # Build solution
  mdmm build --project ./src/MyApp       # Build directory with project
`)

	case "upload":
		fmt.Printf(`
upload - Upload a tool package to Nexus repository

Usage: mdmm upload --tool <type> --version <version> --file <path>

Options:
  --tool      Tool type: dotnet, msbuild, netframework, net  
  --version   Version identifier for the package
  --file      Path to zip file containing the tool

Examples:
  mdmm upload --tool dotnet --version 8.0.0 --file dotnet-8.0.0.zip
  mdmm upload --tool msbuild --version 17.8.0 --file msbuild-17.8.0.zip
`)

	case "onboarding":
		onboarding := ui.NewOnboardingManager(ui.NewUI())
		onboarding.ShowUsagePatterns()
		fmt.Println()
		onboarding.ShowConfigurationHelp()
		return

	case "troubleshooting":
		onboarding := ui.NewOnboardingManager(ui.NewUI())
		onboarding.ShowTroubleshootingHelp()
		return

	default:
		fmt.Printf("Help not available for command: %s\n", command)
		fmt.Println("Use 'mdmm help' for general usage information")
		fmt.Println()
		fmt.Println("Available detailed help topics:")
		fmt.Println("  mdmm help onboarding      # Usage patterns and examples")
		fmt.Println("  mdmm help troubleshooting # Common issues and solutions")
	}
}

// Configuration wizard and helper functions
func runConfigWizard(uiManager *ui.UI) {
	wizard := config.NewConfigWizard(uiManager)
	
	cfg, err := wizard.Run()
	if err != nil {
		uiManager.Error("Configuration wizard failed: %v", err)
		os.Exit(1)
	}
	
	if err := config.Save(cfg, "config.yaml"); err != nil {
		uiManager.Error("Failed to save configuration: %v", err)
		os.Exit(1)
	}
	
	uiManager.Success("Configuration saved successfully!")
	uiManager.Info("You can modify config.yaml manually or run 'mdmm config --init' again")
}

func resetConfig(uiManager *ui.UI) {
	uiManager.Warning("This will reset your configuration to defaults")
	// TODO: Add confirmation prompt
	
	cfg := createDefaultConfig()
	if err := config.Save(cfg, "config.yaml"); err != nil {
		uiManager.Error("Failed to reset configuration: %v", err)
		os.Exit(1)
	}
	
	uiManager.Success("Configuration reset to defaults")
}

func validateConfig(uiManager *ui.UI) {
	cfg, err := config.Load("config.yaml")
	if err != nil {
		uiManager.Error("Failed to load configuration: %v", err)
		os.Exit(1)
	}
	
	if err := config.Validate(cfg); err != nil {
		uiManager.Error("Configuration validation failed: %v", err)
		os.Exit(1)
	}
	
	uiManager.Success("Configuration is valid")
}

func showCurrentConfig(uiManager *ui.UI) {
	cfg, err := config.Load("config.yaml")
	if err != nil {
		uiManager.Error("Failed to load configuration: %v", err)
		uiManager.Info("Run 'mdmm config --init' to create initial configuration")
		return
	}
	
	uiManager.Header("Current Configuration")
	uiManager.Section("Download Settings")
	uiManager.Bullet("Mode: %s", cfg.Download.Mode)
	uiManager.Bullet("Prefer Direct: %t", cfg.Download.PreferDirect)
	uiManager.Bullet("Retry Count: %d", cfg.Download.RetryCount)
	uiManager.Bullet("Timeout: %d seconds", cfg.Download.Timeout)
	
	uiManager.Section("Nexus Repository")
	uiManager.Bullet("Host: %s", cfg.Nexus.Host)
	uiManager.Bullet("Repository: %s", cfg.Nexus.Repo)
	uiManager.Bullet("Username: %s", cfg.Nexus.Username)
	// Don't show password for security
	
	uiManager.Section("Microsoft Settings")
	uiManager.Bullet("User Agent: %s", cfg.Microsoft.UserAgent)
	uiManager.Bullet("API Timeout: %d seconds", cfg.Microsoft.APITimeout)
	uiManager.Bullet("Max File Size: %d bytes", cfg.Microsoft.MaxFileSize)
}

func createDefaultConfig() *config.Config {
	cfg := &config.Config{}
	
	// Download configuration
	cfg.Download.Mode = config.DownloadModeAuto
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

// Helper functions for enhanced version display

func getOSInfo() string {
	return fmt.Sprintf("%s", runtime.GOOS)
}

func getArchInfo() string {
	return fmt.Sprintf("%s", runtime.GOARCH)
}

func getGoVersion() string {
	return runtime.Version()
}

func configExists() bool {
	_, err := os.Stat("config.yaml")
	return err == nil
}

func maskSensitiveInfo(info string) string {
	if info == "" || info == "your-nexus-server.com" {
		return "Not configured"
	}
	// Mask middle part of sensitive information
	if len(info) > 10 {
		return info[:3] + "***" + info[len(info)-3:]
	}
	return "***"
}

func getCurrentDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return "Unknown"
	}
	return dir
}

func getToolsDir() string {
	dir := "./tools"
	if _, err := os.Stat(dir); err != nil {
		return "Not created"
	}
	return dir
}

func checkInternetAccess() string {
	// Simple check - try to resolve a well-known domain
	return "Testing..." // TODO: Implement actual internet check
}