package download

import (
	"context"
	"testing"

	"msbuild-manager/internal/config"
)

// TestDownloadManagerIntegration tests the complete download manager integration.
func TestDownloadManagerIntegration(t *testing.T) {
	cfg := createIntegrationTestConfig()
	manager := NewManager(cfg)

	if manager == nil {
		t.Fatal("NewManager returned nil")
	}

	// Test strategy info retrieval
	info := manager.GetStrategyInfo()
	if info.Name == "" {
		t.Error("Strategy info should have a name")
	}

	// Test listing available strategies
	strategies := manager.ListAvailableStrategies()
	if len(strategies) == 0 {
		t.Error("Should have at least one strategy available")
	}

	// Verify Microsoft strategy is available
	found := false
	for _, strategy := range strategies {
		if strategy.Name == "microsoft" {
			found = true
			break
		}
	}
	if !found {
		t.Error("Microsoft strategy should be available")
	}

	// Test getting strategy by name
	strategy, err := manager.GetStrategyByName("microsoft")
	if err != nil {
		t.Errorf("Failed to get Microsoft strategy: %v", err)
	}
	if strategy == nil {
		t.Error("Microsoft strategy should not be nil")
	}

	// Test getting non-existent strategy
	_, err = manager.GetStrategyByName("nonexistent")
	if err == nil {
		t.Error("Should return error for non-existent strategy")
	}

	// Test connectivity (this will use the detector's TestDownloadURL which might fail)
	ctx := context.Background()
	results := manager.TestConnection(ctx)
	if len(results) == 0 {
		t.Error("Test connection should return results for available strategies")
	}

	// Test stats
	stats, err := manager.GetStats(ctx)
	if err != nil {
		t.Errorf("Failed to get stats: %v", err)
	}
	if stats == nil {
		t.Error("Stats should not be nil")
	}
	if stats.AvailableStrategies == 0 {
		t.Error("Should have at least one available strategy in stats")
	}
}

// TestFactoryFunctionality tests the download strategy factory.
func TestFactoryFunctionality(t *testing.T) {
	cfg := createIntegrationTestConfig()
	factory := NewDownloadStrategyFactory(cfg)

	if factory == nil {
		t.Fatal("NewDownloadStrategyFactory returned nil")
	}

	// Test getting default strategy
	strategy := factory.GetStrategy()
	if strategy == nil {
		t.Error("GetStrategy should return a valid strategy")
	}

	// Test listing strategies
	strategies := factory.ListStrategies()
	if len(strategies) == 0 {
		t.Error("Should have at least one strategy")
	}

	// Verify strategies are sorted by priority
	for i := 1; i < len(strategies); i++ {
		if strategies[i-1].Priority < strategies[i].Priority {
			t.Error("Strategies should be sorted by priority (higher first)")
		}
	}

	// Test different configuration modes
	testModes := []config.DownloadMode{
		config.DownloadModeDirect,
		config.DownloadModeAuto,
	}

	for _, mode := range testModes {
		cfg.Download.Mode = mode
		factory := NewDownloadStrategyFactory(cfg)
		strategy := factory.GetStrategy()
		if strategy == nil {
			t.Errorf("Should get valid strategy for mode %s", mode)
		}
	}
}

// TestAutoStrategyFunctionality tests the auto strategy selection.
func TestAutoStrategyFunctionality(t *testing.T) {
	cfg := createIntegrationTestConfig()
	cfg.Download.Mode = config.DownloadModeAuto
	cfg.Download.PreferDirect = true

	factory := NewDownloadStrategyFactory(cfg)
	strategy := factory.GetStrategy()

	if strategy == nil {
		t.Fatal("Auto strategy should not be nil")
	}

	info := strategy.GetInfo()
	if info.Name != "auto" {
		t.Errorf("Expected auto strategy, got %s", info.Name)
	}

	if info.Priority != 1000 {
		t.Errorf("Auto strategy should have highest priority, got %d", info.Priority)
	}

	// Test with prefer direct = false
	cfg.Download.PreferDirect = false
	factory = NewDownloadStrategyFactory(cfg)
	strategy = factory.GetStrategy()

	if strategy == nil {
		t.Error("Auto strategy should work with prefer direct = false")
	}
}

// TestVersionListingIntegration tests version listing integration.
func TestVersionListingIntegration(t *testing.T) {
	cfg := createIntegrationTestConfig()
	manager := NewManager(cfg)
	ctx := context.Background()

	// Test listing versions for different tools
	tools := []string{"dotnet", "netframework", "net"}

	for _, tool := range tools {
		versions, err := manager.ListVersions(ctx, tool)
		// We expect this might fail due to network issues in tests, but should not panic
		if err != nil {
			t.Logf("Version listing failed for tool %s (expected in test environment): %v", tool, err)
			continue
		}

		if len(versions) == 0 {
			t.Logf("No versions found for tool %s", tool)
		} else {
			t.Logf("Found %d versions for tool %s", len(versions), tool)
		}
	}
}

// TestAvailabilityChecking tests availability checking integration.
func TestAvailabilityChecking(t *testing.T) {
	cfg := createIntegrationTestConfig()
	manager := NewManager(cfg)
	ctx := context.Background()

	// Test availability check for common versions
	testCases := []struct {
		tool    string
		version string
	}{
		{"dotnet", "8.0.0"},
		{"netframework", "4.8.1"},
		{"net", "6.0.0"},
	}

	for _, tc := range testCases {
		available, err := manager.IsAvailable(ctx, tc.tool, tc.version)
		// Network calls might fail in test environment, but should not panic
		if err != nil {
			t.Logf("Availability check failed for %s %s (expected in test environment): %v", tc.tool, tc.version, err)
			continue
		}

		t.Logf("Tool %s version %s availability: %t", tc.tool, tc.version, available)
	}
}

// createIntegrationTestConfig creates a configuration for integration tests.
func createIntegrationTestConfig() *config.Config {
	cfg := &config.Config{}
	
	// Download configuration
	cfg.Download.Mode = config.DownloadModeAuto
	cfg.Download.PreferDirect = true
	cfg.Download.RetryCount = 3
	cfg.Download.Timeout = 300
	
	// Microsoft configuration
	cfg.Microsoft.UserAgent = "MSBuild-Manager-Integration-Test/1.0.0"
	cfg.Microsoft.Headers = make(map[string]string)
	cfg.Microsoft.APITimeout = 30
	cfg.Microsoft.MaxFileSize = 2 * 1024 * 1024 * 1024 // 2GB
	
	// Nexus configuration (with invalid values so it won't be used)
	cfg.Nexus.Host = "your-nexus-server.com"
	cfg.Nexus.Repo = "msbuild-tools"
	cfg.Nexus.Username = "your-username"
	cfg.Nexus.Password = "your-password"
	
	return cfg
}