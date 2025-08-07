# Version History - MS Dev Manager & Migrator (MDMM)

## v1.2.0 (2025-08-07)
### Added
- Interactive tool selection and installation feature (`selectinstall` command)
- User-friendly menu system for selecting MSBuild, .NET, or .NET Framework from Nexus repository
- Step-by-step installation process with confirmation prompts
- Automatic version fetching and display from Nexus repository

### Enhanced
- Improved user experience for tool installation from Nexus repository
- Better error handling and validation for interactive selections
- Comprehensive installation feedback with usage instructions

## v1.1.2 (2025-08-06)
### Fixed
- Unicode character display issues in table functions for better Windows terminal compatibility
- Replaced Unicode box drawing characters (│, ─) with ASCII equivalents (|, -) 
- Improved table rendering across different terminal environments

### Enhanced
- Standalone executable functionality - application no longer requires version.txt file for production deployment
- Embedded version constants ensure version information is always available

## v1.1.0 (2025-08-06)
### Added
- Version information system with `version.txt` file
- Version management PowerShell script (`version.ps1`)
- Version command (`mdmm version`, `mdmm --version`, `mdmm -v`)
- Version display in command headers and help text
- Build date tracking and automatic updates
- Comprehensive version information display (Go version, architecture, etc.)

### Enhanced
- Help command with version information
- Usage text with version and author information
- Better command organization and formatting

### Fixed
- Improved file type detection for downloads
- Enhanced error handling for different download formats (exe, zip, nupkg)
- Better user guidance for installer files

## v1.0.2 (2025-08-06)
### Fixed
- Download handler for netfetch command
- Proper handling of executable downloads vs zip files
- File type detection based on content and URL analysis

## v1.0.1 (2025-08-06)
### Added
- Install command for Nexus repository installations
- Enhanced error handling and user prompts

## v1.0.0 (2025-08-06)
### Initial Release
- Complete .NET ecosystem management (MSBuild, .NET Framework, modern .NET)
- Nexus repository integration
- Microsoft API integration for version detection
- Colored terminal UI with progress reporting
- Batch download operations with regex filtering
- Comprehensive documentation and README
- Enterprise-ready features with authentication support
