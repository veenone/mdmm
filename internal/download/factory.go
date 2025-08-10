package download

import (
	"context"
	"fmt"
	"sort"

	"msbuild-manager/internal/config"
)

// DownloadStrategyFactory creates and manages download strategies.
type DownloadStrategyFactory struct {
	config     *config.Config
	strategies map[string]DownloadStrategy
}

// NewDownloadStrategyFactory creates a new download strategy factory.
func NewDownloadStrategyFactory(cfg *config.Config) *DownloadStrategyFactory {
	factory := &DownloadStrategyFactory{
		config:     cfg,
		strategies: make(map[string]DownloadStrategy),
	}

	factory.initializeStrategies()
	return factory
}

// initializeStrategies initializes all available download strategies.
func (f *DownloadStrategyFactory) initializeStrategies() {
	// Always initialize Microsoft strategy
	f.strategies["microsoft"] = NewMicrosoftStrategy(f.config)

	// Only initialize Nexus strategy if configuration is valid
	if f.isNexusConfigValid() {
		f.strategies["nexus"] = NewNexusStrategy(f.config)
	}
}

// GetStrategy returns the appropriate download strategy based on configuration mode.
func (f *DownloadStrategyFactory) GetStrategy() DownloadStrategy {
	switch f.config.Download.Mode {
	case config.DownloadModeNexus:
		if strategy, exists := f.strategies["nexus"]; exists {
			return strategy
		}
		// Fallback to Microsoft if Nexus is not available
		return f.strategies["microsoft"]
	
	case config.DownloadModeDirect:
		return f.strategies["microsoft"]
	
	case config.DownloadModeAuto:
		return NewAutoStrategy(f.config, f.strategies)
	
	default:
		// Default to auto mode
		return NewAutoStrategy(f.config, f.strategies)
	}
}

// GetStrategyByName returns a specific strategy by name.
func (f *DownloadStrategyFactory) GetStrategyByName(name string) (DownloadStrategy, error) {
	strategy, exists := f.strategies[name]
	if !exists {
		return nil, fmt.Errorf("strategy '%s' not found", name)
	}
	return strategy, nil
}

// ListStrategies returns a list of available strategies.
func (f *DownloadStrategyFactory) ListStrategies() []StrategyInfo {
	var infos []StrategyInfo
	for _, strategy := range f.strategies {
		infos = append(infos, strategy.GetInfo())
	}
	
	// Sort by priority (higher first)
	sort.Slice(infos, func(i, j int) bool {
		return infos[i].Priority > infos[j].Priority
	})
	
	return infos
}

// isNexusConfigValid checks if Nexus configuration is valid.
func (f *DownloadStrategyFactory) isNexusConfigValid() bool {
	return f.config.Nexus.Host != "" &&
		f.config.Nexus.Host != "your-nexus-server.com" &&
		f.config.Nexus.Repo != "" &&
		f.config.Nexus.Username != "" &&
		f.config.Nexus.Username != "your-username" &&
		f.config.Nexus.Password != "" &&
		f.config.Nexus.Password != "your-password"
}

// AutoStrategy implements automatic strategy selection with fallback.
type AutoStrategy struct {
	config     *config.Config
	strategies map[string]DownloadStrategy
	primary    DownloadStrategy
	fallback   DownloadStrategy
}

// NewAutoStrategy creates a new auto-selection strategy.
func NewAutoStrategy(cfg *config.Config, strategies map[string]DownloadStrategy) *AutoStrategy {
	auto := &AutoStrategy{
		config:     cfg,
		strategies: strategies,
	}

	// Determine primary and fallback strategies based on preference
	if cfg.Download.PreferDirect {
		auto.primary = strategies["microsoft"]
		auto.fallback = strategies["nexus"]
	} else {
		auto.primary = strategies["nexus"]
		auto.fallback = strategies["microsoft"]
	}

	// Ensure we have at least Microsoft strategy as fallback
	if auto.fallback == nil {
		auto.fallback = strategies["microsoft"]
	}

	return auto
}

// Download attempts download with primary strategy, falls back on failure.
func (as *AutoStrategy) Download(ctx context.Context, req *DownloadRequest) (*DownloadResponse, error) {
	// Try primary strategy first
	if as.primary != nil {
		if resp, err := as.primary.Download(ctx, req); err == nil {
			return resp, nil
		}
	}

	// Fallback to secondary strategy
	if as.fallback != nil {
		return as.fallback.Download(ctx, req)
	}

	return nil, fmt.Errorf("all download strategies failed")
}

// DownloadWithProgress attempts download with progress reporting.
func (as *AutoStrategy) DownloadWithProgress(ctx context.Context, req *DownloadRequest, callback ProgressCallback) (*DownloadResponse, error) {
	// Try primary strategy first
	if as.primary != nil {
		if progressStrategy, ok := as.primary.(ProgressDownloadStrategy); ok {
			if resp, err := progressStrategy.DownloadWithProgress(ctx, req, callback); err == nil {
				return resp, nil
			}
		}
	}

	// Fallback to secondary strategy
	if as.fallback != nil {
		if progressStrategy, ok := as.fallback.(ProgressDownloadStrategy); ok {
			return progressStrategy.DownloadWithProgress(ctx, req, callback)
		}
		// If fallback doesn't support progress, use regular download
		return as.fallback.Download(ctx, req)
	}

	return nil, fmt.Errorf("all download strategies failed")
}

// IsAvailable checks availability using the most appropriate strategy.
func (as *AutoStrategy) IsAvailable(ctx context.Context, tool, version string) (bool, error) {
	// Check primary strategy first
	if as.primary != nil {
		if available, err := as.primary.IsAvailable(ctx, tool, version); err == nil && available {
			return true, nil
		}
	}

	// Check fallback strategy
	if as.fallback != nil {
		return as.fallback.IsAvailable(ctx, tool, version)
	}

	return false, fmt.Errorf("no strategies available")
}

// ListVersions lists versions from all available strategies.
func (as *AutoStrategy) ListVersions(ctx context.Context, tool string) ([]string, error) {
	var allVersions []string
	var errors []error

	// Collect versions from all strategies
	for _, strategy := range as.strategies {
		if versions, err := strategy.ListVersions(ctx, tool); err == nil {
			allVersions = append(allVersions, versions...)
		} else {
			errors = append(errors, err)
		}
	}

	if len(allVersions) == 0 && len(errors) > 0 {
		return nil, fmt.Errorf("failed to list versions from any strategy: %v", errors)
	}

	// Remove duplicates and return
	return removeDuplicates(allVersions), nil
}

// GetInfo returns information about the auto strategy.
func (as *AutoStrategy) GetInfo() StrategyInfo {
	return StrategyInfo{
		Name:           "auto",
		Description:    "Automatic strategy selection with fallback",
		Priority:       1000, // Highest priority
		SupportedTools: []string{"msbuild", "dotnet", "netframework", "net"},
	}
}

// removeDuplicates removes duplicate strings from a slice.
func removeDuplicates(input []string) []string {
	keys := make(map[string]bool)
	var result []string
	
	for _, item := range input {
		if !keys[item] {
			keys[item] = true
			result = append(result, item)
		}
	}
	
	return result
}