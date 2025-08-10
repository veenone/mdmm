// Package download provides a centralized download management system
// that coordinates between different download strategies and handles
// extraction, caching, and progress reporting.
package download

import (
	"context"
	"fmt"
	"path/filepath"

	"msbuild-manager/internal/config"
	"msbuild-manager/internal/security"
	"msbuild-manager/internal/tools"
	"msbuild-manager/internal/ui"
	"msbuild-manager/internal/utils"
)

// Manager coordinates download operations across different strategies.
type Manager struct {
	factory         *DownloadStrategyFactory
	extractor       *tools.Extractor
	config          *config.Config
	pathValidator   *security.PathValidator
	extractSanitizer *security.ExtractSanitizer
}

// NewManager creates a new download manager.
func NewManager(cfg *config.Config) *Manager {
	return &Manager{
		factory:          NewDownloadStrategyFactory(cfg),
		extractor:        tools.NewExtractor(),
		config:           cfg,
		pathValidator:    security.NewPathValidator(),
		extractSanitizer: security.NewExtractSanitizer(),
	}
}

// DownloadAndExtract downloads a tool version and extracts it to the tools directory.
func (m *Manager) DownloadAndExtract(ctx context.Context, tool, version string, progressReporter ui.ProgressReporter) error {
	strategy := m.factory.GetStrategy()
	
	req := &DownloadRequest{
		Tool:    tool,
		Version: version,
		Context: ctx,
	}

	var resp *DownloadResponse
	var err error

	// Use progress reporting if available
	if progressStrategy, ok := strategy.(ProgressDownloadStrategy); ok && progressReporter != nil {
		callback := func(downloaded, total int64) {
			progressReporter.Report(downloaded, total)
		}
		resp, err = progressStrategy.DownloadWithProgress(ctx, req, callback)
	} else {
		resp, err = strategy.Download(ctx, req)
	}

	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}

	// Security validation: Validate paths
	destDir := filepath.Join("tools", tool, version)
	if safeDestDir, err := m.pathValidator.ValidatePath(destDir); err != nil {
		return fmt.Errorf("invalid destination directory: %w", err)
	} else {
		destDir = safeDestDir
	}
	
	if err := utils.EnsureDir(destDir); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// Security validation: Sanitize filename
	safeFilename, err := m.pathValidator.SanitizeFilename(resp.Filename)
	if err != nil {
		return fmt.Errorf("invalid filename: %w", err)
	}

	// Save file to destination directory with secure permissions
	filePath := filepath.Join(destDir, safeFilename)
	if err := utils.WriteFile(filePath, resp.Data, 0644); err != nil {
		return fmt.Errorf("failed to save file: %w", err)
	}

	// Extract if it's an archive
	if m.shouldExtract(resp) {
		if err := m.secureExtractFile(ctx, resp, destDir); err != nil {
			return fmt.Errorf("failed to extract: %w", err)
		}
	}

	return nil
}

// IsAvailable checks if a tool version is available from any strategy.
func (m *Manager) IsAvailable(ctx context.Context, tool, version string) (bool, error) {
	strategy := m.factory.GetStrategy()
	return strategy.IsAvailable(ctx, tool, version)
}

// ListVersions lists available versions for a tool from all strategies.
func (m *Manager) ListVersions(ctx context.Context, tool string) ([]string, error) {
	strategy := m.factory.GetStrategy()
	return strategy.ListVersions(ctx, tool)
}

// GetStrategyInfo returns information about the current strategy.
func (m *Manager) GetStrategyInfo() StrategyInfo {
	strategy := m.factory.GetStrategy()
	return strategy.GetInfo()
}

// ListAvailableStrategies returns information about all available strategies.
func (m *Manager) ListAvailableStrategies() []StrategyInfo {
	return m.factory.ListStrategies()
}

// GetStrategyByName returns a specific strategy by name.
func (m *Manager) GetStrategyByName(name string) (DownloadStrategy, error) {
	return m.factory.GetStrategyByName(name)
}

// DownloadWithStrategy downloads using a specific strategy by name.
func (m *Manager) DownloadWithStrategy(ctx context.Context, strategyName, tool, version string, progressReporter ui.ProgressReporter) error {
	strategy, err := m.factory.GetStrategyByName(strategyName)
	if err != nil {
		return fmt.Errorf("strategy not found: %w", err)
	}

	req := &DownloadRequest{
		Tool:    tool,
		Version: version,
		Context: ctx,
	}

	var resp *DownloadResponse

	// Use progress reporting if available
	if progressStrategy, ok := strategy.(ProgressDownloadStrategy); ok && progressReporter != nil {
		callback := func(downloaded, total int64) {
			progressReporter.Report(downloaded, total)
		}
		resp, err = progressStrategy.DownloadWithProgress(ctx, req, callback)
	} else {
		resp, err = strategy.Download(ctx, req)
	}

	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}

	// Security validation: Validate paths
	destDir := filepath.Join("tools", tool, version)
	if safeDestDir, err := m.pathValidator.ValidatePath(destDir); err != nil {
		return fmt.Errorf("invalid destination directory: %w", err)
	} else {
		destDir = safeDestDir
	}
	
	if err := utils.EnsureDir(destDir); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// Security validation: Sanitize filename
	safeFilename, err := m.pathValidator.SanitizeFilename(resp.Filename)
	if err != nil {
		return fmt.Errorf("invalid filename: %w", err)
	}

	// Save file to destination directory with secure permissions
	filePath := filepath.Join(destDir, safeFilename)
	if err := utils.WriteFile(filePath, resp.Data, 0644); err != nil {
		return fmt.Errorf("failed to save file: %w", err)
	}

	// Extract if it's an archive
	if m.shouldExtract(resp) {
		if err := m.secureExtractFile(ctx, resp, destDir); err != nil {
			return fmt.Errorf("failed to extract: %w", err)
		}
	}

	return nil
}

// shouldExtract determines if a file should be extracted.
func (m *Manager) shouldExtract(resp *DownloadResponse) bool {
	// Extract zip files
	if resp.ContentType == "application/zip" {
		return true
	}

	// Check file type from metadata
	if fileType, exists := resp.Metadata["file_type"]; exists && fileType == "zip" {
		return true
	}

	// Check filename extension
	if filepath.Ext(resp.Filename) == ".zip" {
		return true
	}

	return false
}

// extractFile extracts an archive file to the destination directory.
func (m *Manager) extractFile(resp *DownloadResponse, destDir string) error {
	fileType := resp.Metadata["file_type"]
	
	switch fileType {
	case "zip":
		return m.extractor.ExtractZip(resp.Data, destDir)
	default:
		// For other types, assume zip if we got here
		return m.extractor.ExtractZip(resp.Data, destDir)
	}
}

// secureExtractFile extracts an archive file with security validations.
func (m *Manager) secureExtractFile(ctx context.Context, resp *DownloadResponse, destDir string) error {
	if resp == nil {
		return fmt.Errorf("response is nil")
	}
	
	// Security validation: Check file type
	fileType := resp.Metadata["file_type"]
	allowedTypes := map[string]bool{
		"zip": true,
	}
	
	if !allowedTypes[fileType] {
		return fmt.Errorf("file type not allowed for extraction: %s", fileType)
	}
	
	// Security validation: Validate destination directory
	safeDestDir, err := m.pathValidator.ValidatePath(destDir)
	if err != nil {
		return fmt.Errorf("invalid destination directory: %w", err)
	}
	
	// Use secure extraction with path validation
	return m.extractor.SecureExtractZip(resp.Data, safeDestDir, m.extractSanitizer)
}

// TestConnection tests connectivity to all configured download sources.
func (m *Manager) TestConnection(ctx context.Context) map[string]error {
	results := make(map[string]error)
	strategies := m.factory.ListStrategies()
	
	for _, info := range strategies {
		strategy, err := m.factory.GetStrategyByName(info.Name)
		if err != nil {
			results[info.Name] = err
			continue
		}
		
		// Test with a simple availability check
		// Use a common tool and version that should exist
		_, err = strategy.IsAvailable(ctx, "dotnet", "8.0.0")
		results[info.Name] = err
	}
	
	return results
}

// GetDownloadStats returns statistics about downloads.
type DownloadStats struct {
	AvailableStrategies int                    `json:"available_strategies"`
	CurrentStrategy     string                 `json:"current_strategy"`
	ConfigMode          string                 `json:"config_mode"`
	ConnectionTests     map[string]bool        `json:"connection_tests"`
}

// GetStats returns download statistics and status.
func (m *Manager) GetStats(ctx context.Context) (*DownloadStats, error) {
	stats := &DownloadStats{
		AvailableStrategies: len(m.factory.strategies),
		CurrentStrategy:     m.factory.GetStrategy().GetInfo().Name,
		ConfigMode:          string(m.config.Download.Mode),
		ConnectionTests:     make(map[string]bool),
	}
	
	// Test connections
	testResults := m.TestConnection(ctx)
	for name, err := range testResults {
		stats.ConnectionTests[name] = err == nil
	}
	
	return stats, nil
}