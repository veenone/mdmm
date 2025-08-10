package tools

import (
	"fmt"
	"os"
	"path/filepath"

	"msbuild-manager/internal/config"
	"msbuild-manager/internal/utils"
)

// Resolver handles tool version resolution and installation management.
type Resolver struct {
	config *config.Config
}

// NewResolver creates a new tool resolver.
func NewResolver(cfg *config.Config) *Resolver {
	return &Resolver{
		config: cfg,
	}
}

// FindOrFetch finds a tool version locally or fetches it if not available.
func (r *Resolver) FindOrFetch(tool string) (string, error) {
	preferredVersions := r.getPreferredVersions(tool)
	if len(preferredVersions) == 0 {
		return "", fmt.Errorf("no preferred versions configured for %s", tool)
	}

	// Try to find each preferred version locally
	for _, version := range preferredVersions {
		toolPath := r.getToolPath(tool, version)
		if utils.FileExists(toolPath) {
			return toolPath, nil
		}
	}

	// If not found locally, return the first preferred version for downloading
	return r.getToolPath(tool, preferredVersions[0]), nil
}

// getPreferredVersions gets preferred versions for a tool from config.
func (r *Resolver) getPreferredVersions(tool string) []string {
	switch tool {
	case "msbuild":
		return r.config.Msbuild.PreferredVersions
	case "dotnet":
		return r.config.Dotnet.PreferredVersions
	case "netframework":
		return r.config.NetFramework.PreferredVersions
	case "net":
		return r.config.Net.PreferredVersions
	default:
		return nil
	}
}

// getToolPath constructs the path to a tool executable.
func (r *Resolver) getToolPath(tool, version string) string {
	toolsDir := "tools"
	
	switch tool {
	case "msbuild":
		return filepath.Join(toolsDir, "msbuild", version, "MSBuild.exe")
	case "dotnet", "net":
		return filepath.Join(toolsDir, "net", version, "dotnet.exe")
	case "netframework":
		return filepath.Join(toolsDir, "netframework", version, "install.exe")
	default:
		return filepath.Join(toolsDir, tool, version, fmt.Sprintf("%s.exe", tool))
	}
}

// GetToolsDirectory returns the directory where tools are stored.
func (r *Resolver) GetToolsDirectory(tool, version string) string {
	return filepath.Join("tools", tool, version)
}

// IsToolInstalled checks if a specific tool version is installed.
func (r *Resolver) IsToolInstalled(tool, version string) bool {
	toolPath := r.getToolPath(tool, version)
	return utils.FileExists(toolPath)
}

// GetInstalledVersions returns a list of locally installed versions for a tool.
func (r *Resolver) GetInstalledVersions(tool string) ([]string, error) {
	toolsDir := filepath.Join("tools", tool)
	
	if !utils.FileExists(toolsDir) {
		return nil, nil
	}

	entries, err := os.ReadDir(toolsDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read tools directory: %w", err)
	}

	var versions []string
	for _, entry := range entries {
		if entry.IsDir() {
			versions = append(versions, entry.Name())
		}
	}

	return versions, nil
}