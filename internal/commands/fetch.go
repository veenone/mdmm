package commands

import (
	"fmt"
	"regexp"

	"msbuild-manager/internal/config"
	"msbuild-manager/internal/nexus"
	"msbuild-manager/internal/tools"
	"msbuild-manager/internal/ui"
	"msbuild-manager/internal/utils"
)

// HandleMSFetch handles the msfetch command.
func HandleMSFetch(uiManager *ui.UI, cfg *config.Config, filter string, uploadToRepo bool) error {
	return handleBatchFetch(uiManager, cfg, "msbuild", "MSBuild", filter, uploadToRepo)
}

// HandleNetFetch handles the netfetch command.
func HandleNetFetch(uiManager *ui.UI, cfg *config.Config, filter string, uploadToRepo bool) error {
	return handleBatchFetch(uiManager, cfg, "netframework", ".NET Framework", filter, uploadToRepo)
}

// HandleDotNetFetch handles the dotnetfetch command.
func HandleDotNetFetch(uiManager *ui.UI, cfg *config.Config, filter string, uploadToRepo bool) error {
	return handleBatchFetch(uiManager, cfg, "net", "Modern .NET", filter, uploadToRepo)
}

// handleBatchFetch performs batch downloading for a specific tool type.
func handleBatchFetch(uiManager *ui.UI, cfg *config.Config, tool, toolDisplayName, filter string, uploadToRepo bool) error {
	uiManager.Section(fmt.Sprintf("%s Batch Download", toolDisplayName))

	detector := tools.NewDetector()
	downloader := tools.NewDownloader()
	var client *nexus.Client
	
	if uploadToRepo {
		client = nexus.NewClient(cfg)
	}

	// Detect available versions
	uiManager.Progress("Detecting available %s versions...", toolDisplayName)
	
	var versions []string
	var err error
	
	switch tool {
	case "msbuild":
		versions, err = detector.DetectMSBuildVersions()
	case "netframework":
		versions, err = detector.DetectNetFrameworkVersions()
	case "net":
		versions, err = detector.DetectModernDotNetVersions()
	default:
		return fmt.Errorf("unsupported tool: %s", tool)
	}
	
	if err != nil {
		return fmt.Errorf("detection failed: %w", err)
	}

	// Apply filter if specified
	if filter != "" {
		uiManager.Info("Applying filter: %s", filter)
		filteredVersions, err := utils.FilterVersions(versions, filter)
		if err != nil {
			return fmt.Errorf("invalid filter regex: %w", err)
		}
		versions = filteredVersions
	}

	if len(versions) == 0 {
		uiManager.Warning("No versions found to download")
		return nil
	}

	uiManager.Success("Found %d %s versions to download", len(versions), toolDisplayName)

	// Download each version
	for i, version := range versions {
		uiManager.Info("Downloading %s version %s (%d/%d)...", toolDisplayName, version, i+1, len(versions))

		// Download from Microsoft
		if err := downloader.DownloadFromMicrosoft(tool, version); err != nil {
			uiManager.Warning("Failed to download %s %s: %v", toolDisplayName, version, err)
			continue
		}

		// Upload to Nexus if requested
		if uploadToRepo && client != nil {
			uiManager.Info("Uploading %s %s to Nexus repository...", toolDisplayName, version)
			if err := uploadVersionToNexus(client, tool, version, uiManager); err != nil {
				uiManager.Warning("Failed to upload %s %s to Nexus: %v", toolDisplayName, version, err)
			} else {
				uiManager.Success("Successfully uploaded %s %s to Nexus", toolDisplayName, version)
			}
		}
	}

	uiManager.Success("Completed downloading %d %s versions", len(versions), toolDisplayName)
	return nil
}

// uploadVersionToNexus uploads a downloaded version to Nexus repository.
func uploadVersionToNexus(client *nexus.Client, tool, version string, uiManager *ui.UI) error {
	// This would implement the logic to create a zip from the downloaded tools
	// and upload it to Nexus. For brevity, this is a placeholder.
	return fmt.Errorf("upload to Nexus not implemented in this example")
}

// applyFilter applies a regex filter to a list of versions.
func applyFilter(versions []string, filter string) ([]string, error) {
	if filter == "" {
		return versions, nil
	}

	re, err := regexp.Compile(filter)
	if err != nil {
		return nil, fmt.Errorf("invalid regex pattern: %w", err)
	}

	var filtered []string
	for _, version := range versions {
		if re.MatchString(version) {
			filtered = append(filtered, version)
		}
	}

	return filtered, nil
}