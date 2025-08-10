package project

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"msbuild-manager/internal/config"
	"msbuild-manager/internal/tools"
	"msbuild-manager/internal/ui"
)

// Builder handles building .NET projects and solutions.
type Builder struct {
	config   *config.Config
	detector *Detector
	resolver *tools.Resolver
	ui       *ui.UI
}

// NewBuilder creates a new project builder.
func NewBuilder(cfg *config.Config, uiManager *ui.UI) *Builder {
	return &Builder{
		config:   cfg,
		detector: NewDetector(),
		resolver: tools.NewResolver(cfg),
		ui:       uiManager,
	}
}

// Build builds a project or solution at the specified path.
func (b *Builder) Build(projectPath string) error {
	b.ui.Progress("Analyzing project: %s", projectPath)

	// Analyze the project
	projectInfo, err := b.detector.AnalyzeProject(projectPath)
	if err != nil {
		return fmt.Errorf("failed to analyze project: %w", err)
	}

	b.ui.Info("Detected project type: %s (SDK-style: %t)", 
		projectInfo.Type, projectInfo.IsSDKStyle)

	// Determine build tool and approach
	if projectInfo.IsSDKStyle {
		return b.buildWithDotNet(projectPath, projectInfo)
	}

	return b.buildWithMSBuild(projectPath, projectInfo)
}

// buildWithDotNet builds using the dotnet CLI for SDK-style projects.
func (b *Builder) buildWithDotNet(projectPath string, projectInfo *ProjectInfo) error {
	b.ui.Progress("Building with dotnet CLI...")

	// Find or fetch dotnet tool
	dotnetPath, err := b.resolver.FindOrFetch("dotnet")
	if err != nil {
		return fmt.Errorf("failed to resolve dotnet tool: %w", err)
	}

	// Build the project
	return b.runCommand(dotnetPath, "build", projectPath, "--configuration", "Release")
}

// buildWithMSBuild builds using MSBuild for traditional projects.
func (b *Builder) buildWithMSBuild(projectPath string, projectInfo *ProjectInfo) error {
	b.ui.Progress("Building with MSBuild...")

	// Find or fetch MSBuild tool
	msbuildPath, err := b.resolver.FindOrFetch("msbuild")
	if err != nil {
		return fmt.Errorf("failed to resolve MSBuild tool: %w", err)
	}

	// Build the project
	return b.runCommand(msbuildPath, projectPath, "/p:Configuration=Release")
}

// runCommand executes a command and reports progress.
func (b *Builder) runCommand(command string, args ...string) error {
	b.ui.Progress("Executing: %s %v", filepath.Base(command), args)

	cmd := exec.Command(command, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("command failed: %w", err)
	}

	b.ui.Success("Build completed successfully")
	return nil
}