// Package commands provides implementation for all CLI commands including
// detection, fetching, building, and management of development tools.
package commands

import (
	"fmt"

	"msbuild-manager/internal/tools"
	"msbuild-manager/internal/ui"
)

// HandleMSDetect handles the msdetect command.
func HandleMSDetect(uiManager *ui.UI) error {
	detector := tools.NewDetector()
	
	versions, err := detector.DetectMSBuildVersions()
	if err != nil {
		return fmt.Errorf("detection failed: %w", err)
	}
	
	uiManager.VersionTable("MSBuild Version Detection", "MSBuild", versions)
	return nil
}

// HandleNetDetect handles the netdetect command.
func HandleNetDetect(uiManager *ui.UI) error {
	detector := tools.NewDetector()
	
	versions, err := detector.DetectNetFrameworkVersions()
	if err != nil {
		return fmt.Errorf("detection failed: %w", err)
	}
	
	uiManager.VersionTable(".NET Framework Version Detection", ".NET Framework", versions)
	return nil
}

// HandleDotNetDetect handles the dotnetdetect command.
func HandleDotNetDetect(uiManager *ui.UI) error {
	detector := tools.NewDetector()
	
	versions, err := detector.DetectModernDotNetVersions()
	if err != nil {
		return fmt.Errorf("detection failed: %w", err)
	}
	
	uiManager.VersionTable("Modern .NET Version Detection", "Modern .NET", versions)
	return nil
}

// HandleTestURL handles the testurl command.
func HandleTestURL(uiManager *ui.UI, tool, version string) error {
	detector := tools.NewDetector()
	
	uiManager.Progress("Testing download URL for %s version %s...", tool, version)
	
	if err := detector.TestDownloadURL(tool, version); err != nil {
		uiManager.Error("URL test failed: %v", err)
		return err
	}
	
	uiManager.Success("URL test passed for %s version %s", tool, version)
	return nil
}