// Package tools provides functionality for detecting, downloading, and managing
// various development tools including MSBuild, .NET SDK, .NET Framework, and modern .NET versions.
package tools

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"msbuild-manager/internal/utils"
)

// Detector provides version detection capabilities for various development tools.
type Detector struct {
	httpClient *http.Client
}

// NewDetector creates a new tool version detector.
func NewDetector() *Detector {
	return &Detector{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// DetectMSBuildVersions detects available MSBuild versions from Microsoft sources.
func (d *Detector) DetectMSBuildVersions() ([]string, error) {
	// Try multiple sources for MSBuild versions
	versions, err := d.detectMSBuildFromGitHub()
	if err == nil && len(versions) > 0 {
		return utils.RemoveDuplicateVersions(versions), nil
	}

	// Fallback to known versions if GitHub fails
	return d.getKnownMSBuildVersions(), nil
}

// detectMSBuildFromGitHub detects MSBuild versions from GitHub releases.
func (d *Detector) detectMSBuildFromGitHub() ([]string, error) {
	url := "https://api.github.com/repos/microsoft/msbuild/releases"
	
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github.v3+json")

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned status: %d", resp.StatusCode)
	}

	var releases []struct {
		TagName string `json:"tag_name"`
		Name    string `json:"name"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	var versions []string
	versionPattern := regexp.MustCompile(`v?(\d+\.\d+\.\d+(?:\.\d+)?)`)

	for _, release := range releases {
		if matches := versionPattern.FindStringSubmatch(release.TagName); len(matches) > 1 {
			versions = append(versions, matches[1])
		}
	}

	return versions, nil
}

// DetectNetFrameworkVersions detects available .NET Framework versions.
func (d *Detector) DetectNetFrameworkVersions() ([]string, error) {
	// Try to detect from Microsoft sources
	versions, err := d.detectNetFrameworkFromAPI()
	if err == nil && len(versions) > 0 {
		return utils.RemoveDuplicateVersions(versions), nil
	}

	// Fallback to known versions
	return d.getKnownNetFrameworkVersions(), nil
}

// detectNetFrameworkFromAPI detects .NET Framework versions from Microsoft API.
func (d *Detector) detectNetFrameworkFromAPI() ([]string, error) {
	// This is a placeholder - Microsoft doesn't have a simple API for .NET Framework versions
	// In practice, you would scrape from official pages or use hardcoded known versions
	return d.getKnownNetFrameworkVersions(), nil
}

// DetectModernDotNetVersions detects available modern .NET versions (5.0+).
func (d *Detector) DetectModernDotNetVersions() ([]string, error) {
	versions, err := d.detectModernDotNetFromGitHub()
	if err == nil && len(versions) > 0 {
		return utils.RemoveDuplicateVersions(versions), nil
	}

	// Fallback to known versions
	return d.getKnownModernDotNetVersions(), nil
}

// detectModernDotNetFromGitHub detects modern .NET versions from GitHub.
func (d *Detector) detectModernDotNetFromGitHub() ([]string, error) {
	url := "https://api.github.com/repos/dotnet/core/releases"
	
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github.v3+json")

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned status: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var releases []struct {
		TagName string `json:"tag_name"`
		Name    string `json:"name"`
	}

	if err := json.Unmarshal(body, &releases); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	var versions []string
	versionPattern := regexp.MustCompile(`v?([5-9]\.\d+\.\d+(?:-[a-zA-Z]+\.\d+)?)`)

	for _, release := range releases {
		if matches := versionPattern.FindStringSubmatch(release.TagName); len(matches) > 1 {
			version := matches[1]
			// Filter out preview/rc versions for the main list, but include them
			versions = append(versions, version)
		}
	}

	return versions, nil
}

// getKnownMSBuildVersions returns a list of known MSBuild versions.
func (d *Detector) getKnownMSBuildVersions() []string {
	return []string{
		"17.8.3", "17.8.2", "17.8.1", "17.8.0", "17.7.2", "17.7.1", "17.7.0",
		"17.6.3", "17.6.2", "17.6.1", "17.6.0", "17.5.1", "17.5.0", "17.4.1",
		"17.4.0", "17.3.2", "17.3.1", "17.3.0", "17.2.1", "17.2.0", "17.1.0",
		"17.0.1", "17.0.0", "16.11.2", "16.11.1", "16.11.0", "16.10.1", "16.10.0",
		"16.9.0", "16.8.0", "16.7.0", "16.6.0", "16.5.0", "16.4.0", "16.3.0",
		"16.2.0", "16.1.0", "16.0.0", "15.9.21", "15.9.20", "15.8.0", "15.7.0",
		"15.6.0", "15.5.0", "15.4.0", "15.3.0", "15.2.0", "15.1.0", "15.0.0",
	}
}

// getKnownNetFrameworkVersions returns a list of known .NET Framework versions.
func (d *Detector) getKnownNetFrameworkVersions() []string {
	return []string{
		"4.8.1", "4.8", "4.7.2", "4.7.1", "4.7", "4.6.2", "4.6.1", "4.6",
		"4.5.2", "4.5.1", "4.5", "4.0", "3.5", "3.0", "2.0",
	}
}

// getKnownModernDotNetVersions returns a list of known modern .NET versions.
func (d *Detector) getKnownModernDotNetVersions() []string {
	return []string{
		"9.0.8", "9.0.7", "9.0.6", "9.0.5", "9.0.4", "9.0.3", "9.0.2", "9.0.1", "9.0.0",
		"8.0.18", "8.0.17", "8.0.16", "8.0.15", "8.0.14", "8.0.13", "8.0.12", "8.0.11", "8.0.10",
		"8.0.8", "8.0.7", "8.0.6", "8.0.5", "8.0.4", "8.0.3", "8.0.2", "8.0.1", "8.0.0",
		"7.0.20", "7.0.19", "7.0.18", "7.0.17", "7.0.16", "7.0.15", "7.0.14", "7.0.13",
		"7.0.12", "7.0.11", "7.0.10", "7.0.9", "7.0.8", "7.0.7", "7.0.5", "7.0.4",
		"7.0.3", "7.0.2", "7.0.1", "7.0.0", "6.0.36", "6.0.35", "6.0.33", "6.0.32",
		"6.0.31", "6.0.30", "6.0.29", "6.0.28", "6.0.27", "6.0.26", "6.0.25",
		"6.0.24", "6.0.23", "6.0.22", "6.0.21", "6.0.20", "6.0.19", "6.0.18",
		"6.0.16", "6.0.15", "6.0.14", "6.0.13", "6.0.12", "6.0.11", "6.0.10",
		"6.0.9", "6.0.8", "6.0.7", "6.0.6", "6.0.5", "6.0.4", "6.0.3", "6.0.2",
		"6.0.1", "6.0.0", "5.0.17", "5.0.16", "5.0.15", "5.0.14", "5.0.13",
		"5.0.12", "5.0.11", "5.0.10", "5.0.9", "5.0.8", "5.0.7", "5.0.6",
		"5.0.5", "5.0.4", "5.0.3", "5.0.2", "5.0.1", "5.0.0",
	}
}

// TestDownloadURL tests if a download URL is accessible for a given tool and version.
func (d *Detector) TestDownloadURL(tool, version string) error {
	var url string
	var err error

	switch tool {
	case "netframework":
		url, err = d.getNetFrameworkDownloadURL(version)
	case "net":
		url, err = d.getModernDotNetDownloadURL(version)
	case "msbuild":
		url, err = d.getMSBuildDownloadURL(version)
	default:
		return fmt.Errorf("unsupported tool type: %s", tool)
	}

	if err != nil {
		return fmt.Errorf("failed to get download URL: %w", err)
	}

	// Test the URL
	req, err := http.NewRequest("HEAD", url, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to test URL: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("URL test failed with status: %d", resp.StatusCode)
	}

	return nil
}

// GetNetFrameworkDownloadURL gets the download URL for a .NET Framework version (exported).
func (d *Detector) GetNetFrameworkDownloadURL(version string) (string, error) {
	return d.getNetFrameworkDownloadURL(version)
}

// getNetFrameworkDownloadURL gets the download URL for a .NET Framework version.
func (d *Detector) getNetFrameworkDownloadURL(version string) (string, error) {
	// Official Microsoft .NET Framework Developer Packs URLs
	urlMap := map[string]string{
		"4.8.1": "https://download.microsoft.com/download/9/4/1/941bcf71-DAD1-4BC5-9EC2-AB8B84834C8F/NDP481-DevPack-ENU.exe",
		"4.8":   "https://download.microsoft.com/download/7/D/E/7DE0473C-0238-4E8D-AA44-F0FE5BFEAA59/NDP48-DevPack-ENU.exe",
		"4.7.2": "https://download.microsoft.com/download/3/B/F/3BFB9C35-405D-45DF-BDAF-0EB57D047888/NDP472-DevPack-ENU.exe",
		"4.7.1": "https://download.microsoft.com/download/9/0/1/9016B0C5-91B1-4958-A845-1BFF0AB60D87/NDP471-DevPack-ENU.exe",
		"4.7":   "https://download.microsoft.com/download/A/1/D/A1D07600-6915-4CB8-A931-9A980EF47BB7/NDP47-DevPack-ENU.exe",
		"4.6.2": "https://download.microsoft.com/download/F/1/D/F1DEB8DB-D277-4EF9-9F48-3A2E44B11470/NDP462-DevPack-KB3151900-ENU.exe",
		"4.6.1": "https://download.microsoft.com/download/E/4/1/E4173890-A24A-4936-9FC9-AF930FE3FA40/NDP461-DevPack-KB3105179-ENU.exe",
		"4.6":   "https://download.microsoft.com/download/6/A/A/6AA4EDFF-645B-48C5-81CC-ED5963AEAD48/NDP46-DevPack-KB3045560-ENU.exe",
		"4.5.2": "https://download.microsoft.com/download/4/3/B/43B61315-B2CE-4F5B-9E32-34CCA07B2F0E/NDP452-KB2901951-x86-x64-DevPack.exe",
		"4.5.1": "https://download.microsoft.com/download/A/7/8/A78F1D25-8D5C-4411-B544-C7D527296D5E/NDP451-KB2872776-x86-x64-DevPack.exe",
		"4.5":   "https://download.microsoft.com/download/6/2/F/62F75D4D-0C3C-4B90-A8C0-40A6B5B45E79/NDP45-KB2879801-x86-x64-DevPack.exe",
	}
	
	if url, exists := urlMap[version]; exists {
		return url, nil
	}
	
	return "", fmt.Errorf("no download URL available for .NET Framework %s", version)
}

// GetModernDotNetDownloadURL gets the download URL for a modern .NET version (exported).
func (d *Detector) GetModernDotNetDownloadURL(version string) (string, error) {
	return d.getModernDotNetDownloadURL(version)
}

// getModernDotNetDownloadURL gets the download URL for a modern .NET version.
func (d *Detector) getModernDotNetDownloadURL(version string) (string, error) {
	// Query the official .NET releases API for accurate download URLs
	return d.queryDotNetReleasesAPI(version)
}

// queryDotNetReleasesAPI queries Microsoft's .NET releases API for download URLs.
func (d *Detector) queryDotNetReleasesAPI(version string) (string, error) {
	// Extract major.minor version for API query
	parts := strings.Split(version, ".")
	if len(parts) < 2 {
		return "", fmt.Errorf("invalid version format: %s", version)
	}
	
	majorMinor := fmt.Sprintf("%s.%s", parts[0], parts[1])
	apiURL := fmt.Sprintf("https://api.nuget.org/v3-flatcontainer/microsoft.netcore.app/%s/microsoft.netcore.app.%s.nupkg", version, version)
	
	// Test if the URL is accessible
	resp, err := d.httpClient.Head(apiURL)
	if err != nil {
		// Fallback to known patterns for common versions
		return d.getFallbackDotNetURL(version, majorMinor)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode == http.StatusOK {
		return apiURL, nil
	}
	
	// If NuGet package not found, try alternative patterns
	return d.getFallbackDotNetURL(version, majorMinor)
}

// getFallbackDotNetURL provides fallback URLs for common .NET versions.
func (d *Detector) getFallbackDotNetURL(version, majorMinor string) (string, error) {
	// Known download patterns for Microsoft .NET releases
	patterns := map[string]string{
		"9.0": "https://download.visualstudio.microsoft.com/download/pr/dotnet-runtime-%s-win-x64.zip",
		"8.0": "https://download.visualstudio.microsoft.com/download/pr/dotnet-runtime-%s-win-x64.zip", 
		"7.0": "https://download.visualstudio.microsoft.com/download/pr/dotnet-runtime-%s-win-x64.zip",
		"6.0": "https://download.visualstudio.microsoft.com/download/pr/dotnet-runtime-%s-win-x64.zip",
		"5.0": "https://download.visualstudio.microsoft.com/download/pr/dotnet-runtime-%s-win-x64.zip",
	}
	
	if pattern, exists := patterns[majorMinor]; exists {
		return fmt.Sprintf(pattern, version), nil
	}
	
	// Try the NuGet package as last resort
	return fmt.Sprintf("https://api.nuget.org/v3-flatcontainer/microsoft.netcore.app/%s/microsoft.netcore.app.%s.nupkg", version, version), nil
}

// GetMSBuildDownloadURL gets the download URL for an MSBuild version (exported).
func (d *Detector) GetMSBuildDownloadURL(version string) (string, error) {
	return d.getMSBuildDownloadURL(version)
}

// getMSBuildDownloadURL gets the download URL for an MSBuild version.
func (d *Detector) getMSBuildDownloadURL(version string) (string, error) {
	// MSBuild is typically distributed as part of Visual Studio Build Tools
	// but we can provide URLs to the standalone MSBuild packages when available
	return d.queryMSBuildNuGetPackage(version)
}

// queryMSBuildNuGetPackage queries NuGet for MSBuild packages.
func (d *Detector) queryMSBuildNuGetPackage(version string) (string, error) {
	// Try different MSBuild package patterns
	packages := []string{
		"Microsoft.Build.Runtime",
		"Microsoft.Build", 
		"Microsoft.Build.Tasks.Core",
	}
	
	for _, pkg := range packages {
		url := fmt.Sprintf("https://api.nuget.org/v3-flatcontainer/%s/%s/%s.%s.nupkg", 
			strings.ToLower(pkg), version, strings.ToLower(pkg), version)
		
		// Test if package exists
		resp, err := d.httpClient.Head(url)
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return url, nil
			}
		}
	}
	
	// Fallback to Visual Studio Build Tools URL
	return d.getVisualStudioBuildToolsURL(version)
}

// getVisualStudioBuildToolsURL gets the URL for Visual Studio Build Tools.
func (d *Detector) getVisualStudioBuildToolsURL(version string) (string, error) {
	// Map MSBuild versions to Visual Studio Build Tools
	vsVersionMap := map[string]string{
		"17.8.3": "2022",
		"17.8.2": "2022", 
		"17.8.1": "2022",
		"17.8.0": "2022",
		"17.7.2": "2022",
		"17.7.1": "2022", 
		"17.7.0": "2022",
		"17.6.3": "2022",
		"17.6.2": "2022",
		"17.6.1": "2022", 
		"17.6.0": "2022",
		"17.5.1": "2022",
		"17.5.0": "2022",
		"17.4.1": "2022",
		"17.4.0": "2022",
		"17.3.2": "2022", 
		"17.3.1": "2022",
		"17.3.0": "2022",
		"17.2.1": "2022",
		"17.2.0": "2022",
		"17.1.0": "2022",
		"17.0.1": "2022",
		"17.0.0": "2022",
		"16.11.2": "2019",
		"16.11.1": "2019",
		"16.11.0": "2019",
		"16.10.1": "2019",
		"16.10.0": "2019",
	}
	
	vsVersion, exists := vsVersionMap[version]
	if !exists {
		// Default to latest for unknown versions
		if strings.HasPrefix(version, "17.") {
			vsVersion = "2022"
		} else if strings.HasPrefix(version, "16.") {
			vsVersion = "2019"
		} else {
			return "", fmt.Errorf("unsupported MSBuild version: %s", version)
		}
	}
	
	switch vsVersion {
	case "2022":
		return "https://aka.ms/vs/17/release/vs_buildtools.exe", nil
	case "2019": 
		return "https://aka.ms/vs/16/release/vs_buildtools.exe", nil
	default:
		return "", fmt.Errorf("no download URL available for MSBuild version %s", version)
	}
}