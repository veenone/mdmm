package commands

import (
	"fmt"

	"msbuild-manager/internal/config"
	"msbuild-manager/internal/project"
	"msbuild-manager/internal/ui"
)

// HandleBuild handles the build command.
func HandleBuild(uiManager *ui.UI, cfg *config.Config, projectPath string) error {
	uiManager.Section("Building Project")
	
	builder := project.NewBuilder(cfg, uiManager)
	
	if err := builder.Build(projectPath); err != nil {
		return fmt.Errorf("build failed: %w", err)
	}
	
	return nil
}