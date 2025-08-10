# MDMM Quick Start Guide - Enhanced Developer Experience

Welcome to the enhanced MS Dev Manager & Migrator (MDMM)! This guide shows you how to quickly get started with the new developer-friendly features.

## 🚀 First Time Setup (30 seconds)

### Option 1: Guided Setup Wizard (Recommended)
```bash
mdmm config --init
```
The wizard will:
- Detect your environment (developer/enterprise/ci-cd)
- Suggest appropriate configuration template
- Guide you through setup step-by-step
- Create optimized configuration

### Option 2: Quick Templates
```bash
# For individual developers
mdmm config --template developer

# For enterprise teams  
mdmm config --template enterprise

# For air-gapped environments
mdmm config --template air-gapped
```

## 🔍 Discover Available Tools

### Check What Microsoft Offers
```bash
mdmm msdetect        # Find MSBuild versions
mdmm netdetect       # Find .NET Framework versions (2.0-4.8.1)
mdmm dotnetdetect    # Find modern .NET versions (5.0+)
```

### See What's Available Everywhere
```bash
mdmm list --tool dotnet --source all      # Check all sources
mdmm list --tool msbuild --source direct  # Check Microsoft only
mdmm list --tool net --source nexus       # Check Nexus only
```

## 📦 Download and Install Tools

### Simple Downloads (Auto-detects best source)
```bash
mdmm download --tool dotnet --version 8.0.0
mdmm download --tool msbuild --version 17.8
mdmm download --tool netframework --version 4.8.1
```

### Specify Download Source
```bash
# Force direct from Microsoft
mdmm download --tool dotnet --version 8.0.0 --source direct

# Use only Nexus repository  
mdmm download --tool msbuild --version 17.8 --source nexus

# Let tool decide (default)
mdmm download --tool net --version 9.0.0 --source auto
```

## 🎯 Batch Operations

### Preview What You'll Download (Dry Run)
```bash
mdmm msfetch --filter "17\\..*" --dry-run           # Preview MSBuild 17.x
mdmm netfetch --filter "4\\.[8-9].*" --dry-run      # Preview .NET Framework 4.8+  
mdmm dotnetfetch --filter "[6-9]\\..*" --dry-run    # Preview .NET 6.0+
```

### Bulk Download and Upload
```bash
# Download MSBuild 17.x versions and upload to Nexus
mdmm msfetch --filter "17\\..*" --upload

# Download latest .NET Framework versions
mdmm netfetch --filter "4\\.[8-9].*"

# Download modern .NET versions
mdmm dotnetfetch --filter "[8-9]\\..*"
```

## 🏗️ Build Projects  

### Simple Building
```bash
mdmm build                           # Build current directory
mdmm build --project MyApp.csproj    # Build specific project
mdmm build --project MySolution.sln  # Build solution
```

The build command automatically:
- Detects project type (SDK-style vs traditional)
- Downloads required tools if missing
- Uses appropriate build tool

## 🔧 Configuration Management

### View Current Configuration
```bash
mdmm config                # Show summary
mdmm config --show         # Show detailed configuration  
mdmm version              # Show system info + config status
```

### Validate and Fix Configuration
```bash
mdmm config --validate    # Check if configuration is valid
mdmm config --reset       # Reset to defaults if corrupted
```

## 📊 System Health and Diagnostics

### Check System Status
```bash
mdmm version              # Comprehensive system information
mdmm download-status      # Check download system health
mdmm download-test        # Test connectivity to all sources
```

### Generate Reports
```bash
mdmm report                                    # Generate markdown report
mdmm report --format json --output report.json # Generate JSON report
```

## 🆘 Getting Help

### General Help
```bash
mdmm help                 # Main help with categorized commands
mdmm help onboarding      # Usage patterns and examples
mdmm help troubleshooting # Common problems and solutions
```

### Command-Specific Help
```bash
mdmm help config          # Configuration help
mdmm help download        # Download command details
mdmm help msfetch         # Batch download help
mdmm download --help      # Also works this way
```

## 🎨 Understanding the Visual Interface

### Status Indicators
- ✅ **Green checkmark**: Success/Valid
- ❌ **Red X**: Error/Invalid  
- ⚠️ **Yellow warning**: Warning/Attention needed
- 🔍 **Magnifying glass**: Detection/Discovery
- 📦 **Package**: Download/Install
- 🔧 **Wrench**: Configuration/Setup

### Information Boxes
```
┌────────────────────────────────────────────────────────────┐
│                        Download Modes                        │
├────────────────────────────────────────────────────────────┤
│ auto: Try direct first, fallback to Nexus (recommended)      │
│ direct: Download only from Microsoft (requires internet)     │  
│ nexus: Use only Nexus repository (enterprise/air-gapped)     │
└────────────────────────────────────────────────────────────┘
```

### Command Suggestions
When you see this format, copy and run the suggested command:
```
💡 Quick start:
   mdmm config --init
```

## 🏢 Environment-Specific Tips

### Individual Developers
```bash
# Optimal setup for individual use
mdmm config --init    # Choose "developer" template
# Uses direct downloads, latest versions, minimal configuration
```

### Enterprise Teams  
```bash
# Optimal setup for teams
mdmm config --init    # Choose "enterprise" template
# Uses auto mode, Nexus fallback, stable versions, team sharing
```

### Air-gapped Environments
```bash
# Setup for air-gapped/secure environments
mdmm config --init    # Choose "air-gapped" template  
# Uses Nexus only, conservative versions, no internet
```

### CI/CD Pipelines
```bash
# Optimal for build automation
mdmm config --init    # Choose "ci-cd" template
# Uses optimized timeouts, reliable fallbacks, specific versions
```

## 🚨 Troubleshooting Common Issues

### Configuration Problems
```bash
mdmm config --validate     # Check what's wrong
mdmm config --reset        # Reset to defaults
mdmm help troubleshooting  # Detailed troubleshooting guide
```

### Download Failures
```bash
mdmm download-test          # Test connectivity
mdmm download --source direct --tool dotnet --version 8.0.0   # Try different source
mdmm version               # Check system status
```

### Build Issues
```bash
mdmm list --tool dotnet     # Verify tools are installed
mdmm build --project .      # Try building current directory
mdmm download --tool msbuild --version 17.8  # Install missing tools
```

## 💡 Pro Tips

1. **Use dry-run first**: Always test batch operations with `--dry-run`
2. **Check multiple sources**: Use `--source all` to see all available versions
3. **Keep config current**: Run `mdmm config --validate` periodically  
4. **Use templates**: Start with templates and customize as needed
5. **Read the suggestions**: Error messages include helpful suggestions
6. **Leverage auto-detection**: Let MDMM choose the best download source

## 📞 Need More Help?

- `mdmm help` - General usage information
- `mdmm help troubleshooting` - Detailed problem-solving guide
- `mdmm version` - System status and configuration check
- `mdmm download-status` - Download system health check

The enhanced MDMM is designed to be intuitive and self-documenting. Most operations provide helpful feedback and suggestions to guide you to success!