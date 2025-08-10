package commands

import (
	"context"
	"fmt"
	"time"

	"msbuild-manager/internal/config"
	"msbuild-manager/internal/download"
	"msbuild-manager/internal/ui"
)

// HandleDownload handles the download command using the new download manager.
func HandleDownload(uiManager *ui.UI, cfg *config.Config, tool, version string) error {
	uiManager.Section(fmt.Sprintf("Downloading %s version %s", tool, version))
	
	// Create download manager
	manager := download.NewManager(cfg)
	
	// Create context with timeout
	timeout := time.Duration(cfg.Download.Timeout) * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	
	// Show strategy information
	strategyInfo := manager.GetStrategyInfo()
	uiManager.Info("Using download strategy: %s (%s)", strategyInfo.Name, strategyInfo.Description)
	
	// Create progress reporter
	progressReporter := ui.NewConsoleProgressReporter()
	defer progressReporter.Done()
	
	uiManager.Progress("Starting download...")
	
	// Download and extract
	if err := manager.DownloadAndExtract(ctx, tool, version, progressReporter); err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	
	uiManager.Success("Successfully downloaded %s version %s", tool, version)
	return nil
}

// HandleInstall handles the install command (download from Nexus only).
func HandleInstall(uiManager *ui.UI, cfg *config.Config, tool, version string) error {
	uiManager.Section(fmt.Sprintf("Installing %s version %s from Nexus", tool, version))
	
	// Create download manager
	manager := download.NewManager(cfg)
	
	// Create context with timeout
	timeout := time.Duration(cfg.Download.Timeout) * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	
	// Force Nexus strategy
	uiManager.Progress("Using Nexus repository...")
	
	// Create progress reporter
	progressReporter := ui.NewConsoleProgressReporter()
	defer progressReporter.Done()
	
	// Download using Nexus strategy specifically
	if err := manager.DownloadWithStrategy(ctx, "nexus", tool, version, progressReporter); err != nil {
		return fmt.Errorf("nexus install failed: %w", err)
	}
	
	uiManager.Success("Successfully installed %s version %s from Nexus", tool, version)
	return nil
}

// HandleDownloadStatus shows download system status and available strategies.
func HandleDownloadStatus(uiManager *ui.UI, cfg *config.Config) error {
	uiManager.Section("Download System Status")
	
	manager := download.NewManager(cfg)
	
	// Create context for testing
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	
	// Get and display statistics
	stats, err := manager.GetStats(ctx)
	if err != nil {
		return fmt.Errorf("failed to get stats: %w", err)
	}
	
	uiManager.Info("Configuration Mode: %s", stats.ConfigMode)
	uiManager.Info("Current Strategy: %s", stats.CurrentStrategy)
	uiManager.Info("Available Strategies: %d", stats.AvailableStrategies)
	
	// Show available strategies
	uiManager.Progress("Available Download Strategies:")
	strategies := manager.ListAvailableStrategies()
	for _, strategy := range strategies {
		status := "❌"
		if stats.ConnectionTests[strategy.Name] {
			status = "✅"
		}
		uiManager.Info("  %s %s - %s (Priority: %d)", status, strategy.Name, strategy.Description, strategy.Priority)
	}
	
	return nil
}

// HandleDownloadTest tests connectivity to all download sources.
func HandleDownloadTest(uiManager *ui.UI, cfg *config.Config) error {
	uiManager.Section("Testing Download Sources")
	
	manager := download.NewManager(cfg)
	
	// Create context for testing
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	
	// Test all connections
	results := manager.TestConnection(ctx)
	
	for name, err := range results {
		if err != nil {
			uiManager.Warning("❌ %s: %v", name, err)
		} else {
			uiManager.Success("✅ %s: Connection successful", name)
		}
	}
	
	return nil
}