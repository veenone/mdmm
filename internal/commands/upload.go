package commands

import (
	"fmt"

	"msbuild-manager/internal/config"
	"msbuild-manager/internal/nexus"
	"msbuild-manager/internal/ui"
)

// HandleUpload handles the upload command.
func HandleUpload(uiManager *ui.UI, cfg *config.Config, tool, version, filePath string) error {
	uiManager.Section(fmt.Sprintf("Uploading %s version %s to Nexus", tool, version))
	
	client := nexus.NewClient(cfg)
	
	uiManager.Progress("Uploading to Nexus repository...")
	
	if err := client.UploadArtifact(tool, version, filePath); err != nil {
		return fmt.Errorf("upload failed: %w", err)
	}
	
	uiManager.Success("Successfully uploaded %s version %s to Nexus", tool, version)
	return nil
}