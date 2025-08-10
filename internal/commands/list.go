package commands

import (
	"context"
	"fmt"
	"time"

	"msbuild-manager/internal/config"
	"msbuild-manager/internal/download"
	"msbuild-manager/internal/ui"
	"msbuild-manager/internal/utils"
)

// HandleList handles the list command using the new download manager.
func HandleList(uiManager *ui.UI, cfg *config.Config, tool string) error {
	uiManager.Section(fmt.Sprintf("Listing available %s versions", tool))
	
	// Create download manager
	manager := download.NewManager(cfg)
	
	// Create context with timeout
	timeout := time.Duration(cfg.Download.Timeout) * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	
	// Show which strategy is being used
	strategyInfo := manager.GetStrategyInfo()
	uiManager.Info("Using download strategy: %s (%s)", strategyInfo.Name, strategyInfo.Description)
	
	uiManager.Progress("Querying available versions...")
	
	versions, err := manager.ListVersions(ctx, tool)
	if err != nil {
		return fmt.Errorf("failed to list versions: %w", err)
	}
	
	if len(versions) == 0 {
		uiManager.Warning("No versions found for %s", tool)
		return nil
	}
	
	// Sort versions (newest first)
	sortedVersions := utils.SortVersions(versions)
	
	uiManager.Success("Found %d versions for %s:", len(sortedVersions), tool)
	
	// Display versions with source indication
	strategies := manager.ListAvailableStrategies()
	if len(strategies) > 1 {
		// Show versions with source annotations if multiple strategies are available
		for _, version := range sortedVersions {
			sources := []string{}
			for _, strategy := range strategies {
				if s, err := manager.GetStrategyByName(strategy.Name); err == nil {
					if available, err := s.IsAvailable(ctx, tool, version); err == nil && available {
						sources = append(sources, strategy.Name)
					}
				}
			}
			if len(sources) > 0 {
				uiManager.Bullet("%s (available from: %s)", version, fmt.Sprintf("%v", sources))
			} else {
				uiManager.Bullet(version)
			}
		}
	} else {
		// Simple listing if only one strategy
		for _, version := range sortedVersions {
			uiManager.Bullet(version)
		}
	}
	
	return nil
}