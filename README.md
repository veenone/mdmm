# MS Dev Manager & Migrator (MDMM)

A comprehensive tool for managing MSBuild, .NET SDK, .NET Framework, and modern .NET versions across enterprise development environments.

## Overview

MS Dev Manager & Migrator (MDMM) solves the "works on my machine" problem by ensuring consistent build tools across development environments. It provides flexible version management capabilities through integration with Nexus repositories, making it particularly valuable in enterprise scenarios where standardized tooling is critical for reproducible builds.

The tool supports the complete Microsoft .NET ecosystem:
- **MSBuild**: Build engine versions (14.3-17.15)
- **.NET SDK**: Legacy .NET Core SDK versions
- **.NET Framework**: Legacy framework versions (2.0-4.8.1)
- **Modern .NET**: Unified platform versions (5.0-9.0+)

## Features

### 🔧 **Tool Management**
- **Smart Resolution**: Automatically checks local tools directory for preferred versions
- **Fallback Downloads**: Downloads from Nexus repository if tools aren't available locally
- **Project Detection**: Analyzes project files to determine SDK-style vs traditional projects
- **Automatic Selection**: Uses configuration-defined preferred versions

### 🌐 **Microsoft Integration**
- **Official Sources**: Downloads directly from Microsoft's official distribution channels
- **Version Detection**: Automatically discovers available versions from Microsoft APIs
- **Bulk Operations**: Download multiple versions with regex filtering
- **Retry Logic**: Robust network operations with exponential backoff

### 🎨 **User Experience**
- **Colored Output**: Professional terminal interface with ANSI colors
- **Progress Reporting**: Real-time download progress with speed and ETA
- **Interactive Feedback**: Visual indicators for success, warnings, and errors
- **Structured Display**: Clear section headers and bullet-point formatting

### 🏢 **Enterprise Features**
- **Nexus Integration**: Full support for artifact repository storage and retrieval
- **Authentication**: Configurable credentials for repository access
- **Batch Operations**: Automated bulk downloads and uploads
- **Configuration Management**: YAML-based settings with sensible defaults

## Recent Improvements (v1.2.0)

### 🔧 **Bug Fixes**
- **Fixed Installation Extraction**: Resolved "invalid file path: ./" errors during tool installation
- **Improved Nexus Connectivity**: Enhanced repository connection and asset discovery
- **Robust Path Handling**: Better handling of zip archive entries with problematic paths

### ⚡ **Enhancements**  
- **Enhanced Debugging**: Added comprehensive progress tracking and debug output
- **Better Error Messages**: More descriptive error reporting for troubleshooting
- **Improved Filtering**: Enhanced tool version filtering and path pattern matching

## Installation

1. Download the latest release binary for your platform
2. Place the executable in your PATH
3. Run the tool to generate default configuration

## Quick Start

```bash
# Generate default configuration
mdmm list --tool msbuild

# Detect available MSBuild versions
mdmm msdetect

# Download a specific version
mdmm download --tool msbuild --version 17.8

# Build a project (auto-downloads required tools)
mdmm build --project ./MyProject.csproj
```

## Commands

### Core Commands

#### `build --project <path>`
Builds a .NET project with automatic tool resolution.
- Detects project type (SDK-style vs traditional)
- Selects appropriate build tool (dotnet CLI vs MSBuild)
- Auto-downloads required tools if not available locally

#### `download --tool <type> --version <version>`
Downloads a specific tool version from Nexus repository.
- **Tool Types**: `dotnet`, `msbuild`, `netframework`, `net`
- Extracts to local `tools/` directory structure
- Supports retry logic with progress reporting
- **v1.2.0**: Enhanced extraction with robust path handling

#### `install --tool <type> --version <version>`
Downloads and installs a specific tool version from Nexus repository.
- Same functionality as download command with installation confirmation
- **v1.2.0**: Fixed extraction issues and improved reliability
- Provides detailed installation progress and completion status

#### `upload --tool <type> --version <version> --file <zip>`
Uploads tool packages to Nexus repository.
- Organizes by tool type and version
- Supports all tool types with proper metadata

#### `list --tool <type>`
Lists available versions in Nexus repository.
- Queries Nexus REST API for version discovery
- Displays in user-friendly format
- **v1.2.0**: Enhanced filtering and connectivity for reliable version retrieval

### Detection Commands

#### `version`
Displays application version and build information.
```bash
▶ MS Dev Manager & Migrator (MDMM) v1.2.0
  • Version: 1.2.0
  • Build Date: 2025-08-07
  • Author: Achmad Fienan Rahardianto
  • Email: veenone@gmail.com
  • Go Version: go1.24.5
  • Architecture: windows/amd64
```

#### `msdetect`
Detects available MSBuild versions from Microsoft sources.
```bash
▶ MSBuild Version Detection
✓ Found 35 MSBuild versions:
  • 17.8
  • 17.7
  • 16.11
  # ... more versions
```

#### `netdetect`
Detects available .NET Framework versions (2.0-4.8.1).
```bash
▶ .NET Framework Version Detection
✓ Found 15 .NET Framework versions:
  • 4.8.1
  • 4.8
  • 4.7.2
  # ... more versions
```

#### `dotnetdetect`
Detects available modern .NET versions (5.0+).
```bash
▶ Modern .NET Version Detection
✓ Found 45 modern .NET versions:
  • 9.0.0
  • 8.0.8
  • 8.0.7
  # ... more versions
```

### Batch Operations

#### `msfetch --filter <regex> --upload`
Bulk download MSBuild versions from Microsoft.
- **Filter**: Optional regex to filter versions
- **Upload**: Automatically upload to Nexus after download

#### `netfetch --filter <regex> --upload`
Bulk download .NET Framework versions from Microsoft.
- Supports same filtering and upload options as `msfetch`

#### `dotnetfetch --filter <regex> --upload`
Bulk download modern .NET versions from Microsoft.
- Targets .NET 5.0+ unified platform versions

### Examples

```bash
# Download specific versions
mdmm download --tool msbuild --version 17.8
mdmm download --tool netframework --version 4.8
mdmm download --tool net --version 8.0

# Install specific versions (v1.2.0+)
mdmm install --tool msbuild --version 17.7
mdmm install --tool net --version 9.0

# Bulk operations with filtering
mdmm msfetch --filter "17\\..*" --upload
mdmm netfetch --filter "4\\.[78].*"
mdmm dotnetfetch --filter "[89]\\..*" --upload

# List available versions (enhanced in v1.2.0)
mdmm list --tool msbuild
mdmm list --tool netframework
mdmm list --tool net

# Build projects
mdmm build --project ./MyApp.csproj
mdmm build --project ./LegacyApp.csproj
mdmm build --project ./MySolution.sln
```

## Configuration

The tool uses a `config.yaml` file for settings. If missing, it generates defaults:

```yaml
nexus:
    host: http://nexus.local
    repo: msbuild-tools
    username: admin
    password: admin123
msbuild:
    preferred_versions:
        - "17.8"
        - "16.11"
dotnet:
    preferred_versions:
        - 6.0.414
        - 3.1.426
netframework:
    preferred_versions:
        - "4.8"
        - 4.7.2
        - 4.6.2
net:
    preferred_versions:
        - "8.0"
        - "7.0"
        - "6.0"
```

### Configuration Options

- **nexus.host**: Nexus repository base URL
- **nexus.repo**: Repository name for tool storage
- **nexus.username/password**: Authentication credentials
- **preferred_versions**: Default versions for automatic tool resolution

## Architecture

### Tool Type Differentiation

| Tool Type | Description | Version Range | Directory |
|-----------|-------------|---------------|-----------|
| `msbuild` | Build engine | 14.3-17.15 | `tools/msbuild/` |
| `dotnet` | Legacy .NET Core SDK | 2.x-6.x | `tools/dotnet-sdk/` |
| `netframework` | Legacy .NET Framework | 2.0-4.8.1 | `tools/netframework/` |
| `net` | Modern unified .NET | 5.0-9.0+ | `tools/net/` |

### Project Detection Logic

1. **SDK-Style Projects**: Contains `<Project Sdk="...">` → Uses `dotnet` CLI
2. **Traditional Projects**: Classic MSBuild format → Uses `msbuild.exe`
3. **Solution Files**: Analyzes contained projects → Mixed approach

### Download Sources

- **MSBuild**: Official Microsoft Build Tools downloads
- **.NET Framework**: Microsoft Developer Pack distributions  
- **Modern .NET**: GitHub releases API and official channels
- **Fallback**: Nexus repository for enterprise distribution

## Advanced Usage

### Regex Filtering Examples

```bash
# Download only .NET 8.x versions
mdmm dotnetfetch --filter "8\\.[0-9]+\\.[0-9]+"

# Download MSBuild 17.x versions
mdmm msfetch --filter "17\\.[0-9]+"

# Download .NET Framework 4.8.x versions
mdmm netfetch --filter "4\\.8\\.[0-9]+"
```

### Enterprise Deployment

1. **Central Configuration**: Deploy `config.yaml` with enterprise Nexus settings
2. **Batch Seeding**: Use fetch commands to populate Nexus repository
3. **Team Distribution**: Teams download from centralized Nexus
4. **Version Policies**: Use preferred_versions for organization standards

### CI/CD Integration

```yaml
# Azure DevOps Pipeline
- task: PowerShell@2
  displayName: 'Setup Build Tools'
  inputs:
    script: |
      .\mdmm.exe download --tool msbuild --version 17.8
      .\mdmm.exe build --project .\src\MyApp.csproj
```

## Troubleshooting

### Common Issues

**Configuration Missing**
```
⚠ config.yaml not found, generating default configuration
✓ Default configuration generated at config.yaml
```
*Solution*: Review and update generated config.yaml with your Nexus settings.

**Download Failures**
```
⚠ Failed to download MSBuild 17.8: connection timeout
```
*Solution*: Check network connectivity and Nexus repository accessibility.

**Build Tool Not Found**
```
✗ MSBuild 17.8 not found locally and download failed
```
*Solution*: Verify preferred_versions in config.yaml and Nexus availability.

**Extraction Errors (Fixed in v1.2.0)**
```
✖ Extraction failed: failed to extract ./: invalid file path: ./
```
*Solution*: This issue has been resolved in v1.2.0. The tool now properly handles problematic zip archive entries.

**List Command Returns No Results (Fixed in v1.2.0)**
```
⏳ Total unique versions found: 0
```
*Solution*: This connectivity issue has been resolved in v1.2.0. The tool now properly filters and retrieves versions from Nexus repository.

### Debug Mode

Set environment variable for verbose logging:
```bash
set MDMM_DEBUG=1
mdmm.exe build --project myapp.csproj
```

## Contributing

Contributions are welcome! Please feel free to submit issues and pull requests.

### Development Setup

```bash
git clone https://github.com/veenone/ms-dev-manager-migrator
cd ms-dev-manager-migrator
go mod tidy
go build
```

### Version Management

The application uses a version management system with `version.txt` and automated scripts:

#### Using the Version Script

```powershell
# Show current version
.\version.ps1 show

# Set specific version
.\version.ps1 set 1.2.3

# Increment versions
.\version.ps1 patch    # 1.0.0 -> 1.0.1
.\version.ps1 minor    # 1.0.0 -> 1.1.0  
.\version.ps1 major    # 1.0.0 -> 2.0.0

# Show help
.\version.ps1 help
```

#### Manual Version Updates

1. **Update `version.txt`**: Change the version number
2. **Update Build Date**: Modify `BuildDate` constant in `main.go`
3. **Rebuild**: Run `go build -o mdmm.exe main.go`
4. **Test**: Run `.\mdmm.exe version` to verify

#### Version Information Display

The version is displayed in:
- `mdmm version` command output
- Application headers for batch operations
- Help text and usage information
- Build metadata (Go version, architecture, build date)

**Author**: Achmad Fienan Rahardianto  
**GitHub**: [@veenone](https://github.com/veenone)  
**Email**: veenone@gmail.com

## License

MIT License - see LICENSE file for details.

## Support

For support, issues, or feature requests:

1. **GitHub Issues**: [Submit an issue](https://github.com/veenone/ms-dev-manager-migrator/issues)
2. **Email**: veenone@gmail.com
3. **Documentation**: Check this README for common questions

**Author**: Achmad Fienan Rahardianto  
**Maintainer**: veenone@gmail.com

---

**MS Dev Manager & Migrator (MDMM)** - Consistent .NET tooling across enterprise environments.
