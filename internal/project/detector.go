// Package project provides functionality for detecting and analyzing .NET project
// types and structures, including SDK-style projects and traditional .NET Framework projects.
package project

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"msbuild-manager/internal/utils"
)

// Detector handles project type detection and analysis.
type Detector struct{}

// NewDetector creates a new project detector.
func NewDetector() *Detector {
	return &Detector{}
}

// ProjectInfo contains information about a detected project.
type ProjectInfo struct {
	Path        string
	Type        ProjectType
	IsSDKStyle  bool
	FrameworkVersion string
	ProjectFiles []string
}

// ProjectType represents the type of project detected.
type ProjectType int

const (
	ProjectTypeUnknown ProjectType = iota
	ProjectTypeCSharp
	ProjectTypeVBNet
	ProjectTypeFSharp
	ProjectTypeSolution
	ProjectTypeDirectory
)

// String returns the string representation of the project type.
func (pt ProjectType) String() string {
	switch pt {
	case ProjectTypeCSharp:
		return "C#"
	case ProjectTypeVBNet:
		return "VB.NET"
	case ProjectTypeFSharp:
		return "F#"
	case ProjectTypeSolution:
		return "Solution"
	case ProjectTypeDirectory:
		return "Directory"
	default:
		return "Unknown"
	}
}

// AnalyzeProject analyzes a project path and returns project information.
func (d *Detector) AnalyzeProject(path string) (*ProjectInfo, error) {
	info := &ProjectInfo{
		Path: path,
		Type: ProjectTypeUnknown,
	}

	// Check if path exists
	if !utils.FileExists(path) {
		return nil, fmt.Errorf("path does not exist: %s", path)
	}

	// Get file info
	fileInfo, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("failed to stat path: %w", err)
	}

	if fileInfo.IsDir() {
		return d.analyzeDirectory(path, info)
	}

	return d.analyzeFile(path, info)
}

// analyzeDirectory analyzes a directory for project files.
func (d *Detector) analyzeDirectory(dirPath string, info *ProjectInfo) (*ProjectInfo, error) {
	info.Type = ProjectTypeDirectory

	// Look for solution files first
	solutionFiles, err := d.findFilesByPattern(dirPath, "*.sln")
	if err != nil {
		return nil, fmt.Errorf("failed to search for solution files: %w", err)
	}

	if len(solutionFiles) > 0 {
		// Analyze the first solution file found
		return d.analyzeFile(solutionFiles[0], info)
	}

	// Look for project files
	projectFiles, err := d.findProjectFiles(dirPath)
	if err != nil {
		return nil, fmt.Errorf("failed to search for project files: %w", err)
	}

	info.ProjectFiles = projectFiles

	if len(projectFiles) == 0 {
		return info, nil
	}

	// Analyze the first project file to determine SDK style
	if len(projectFiles) > 0 {
		firstProject := projectFiles[0]
		isSDK, err := d.IsSDKStyleProject(firstProject)
		if err != nil {
			return nil, fmt.Errorf("failed to analyze project file: %w", err)
		}
		info.IsSDKStyle = isSDK
		info.Type = d.getProjectTypeFromExtension(firstProject)
	}

	return info, nil
}

// analyzeFile analyzes a specific project or solution file.
func (d *Detector) analyzeFile(filePath string, info *ProjectInfo) (*ProjectInfo, error) {
	info.Path = filePath
	
	ext := strings.ToLower(filepath.Ext(filePath))
	
	switch ext {
	case ".sln":
		info.Type = ProjectTypeSolution
		return d.analyzeSolutionFile(filePath, info)
	case ".csproj":
		info.Type = ProjectTypeCSharp
		return d.analyzeProjectFile(filePath, info)
	case ".vbproj":
		info.Type = ProjectTypeVBNet
		return d.analyzeProjectFile(filePath, info)
	case ".fsproj":
		info.Type = ProjectTypeFSharp
		return d.analyzeProjectFile(filePath, info)
	default:
		return info, fmt.Errorf("unsupported file type: %s", ext)
	}
}

// analyzeProjectFile analyzes a project file for SDK style and framework version.
func (d *Detector) analyzeProjectFile(filePath string, info *ProjectInfo) (*ProjectInfo, error) {
	isSDK, err := d.IsSDKStyleProject(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to determine SDK style: %w", err)
	}
	
	info.IsSDKStyle = isSDK
	info.ProjectFiles = []string{filePath}
	
	// Try to determine framework version
	framework, err := d.getFrameworkVersion(filePath)
	if err == nil {
		info.FrameworkVersion = framework
	}
	
	return info, nil
}

// analyzeSolutionFile analyzes a solution file.
func (d *Detector) analyzeSolutionFile(filePath string, info *ProjectInfo) (*ProjectInfo, error) {
	// For solution files, we'd typically parse the .sln file to find project references
	// For now, we'll just mark it as a solution
	info.Type = ProjectTypeSolution
	info.ProjectFiles = []string{filePath}
	return info, nil
}

// IsSDKStyleProject determines if a project file uses the SDK-style format.
func (d *Detector) IsSDKStyleProject(path string) (bool, error) {
	// Handle directory case
	fileInfo, err := os.Stat(path)
	if err != nil {
		return false, fmt.Errorf("failed to stat path: %w", err)
	}

	if fileInfo.IsDir() {
		// Look for project files in the directory
		projectFiles, err := d.findProjectFiles(path)
		if err != nil {
			return false, fmt.Errorf("failed to find project files: %w", err)
		}
		
		if len(projectFiles) == 0 {
			return false, fmt.Errorf("no project files found in directory")
		}
		
		// Check the first project file
		path = projectFiles[0]
	}

	// Read and analyze the project file
	file, err := os.Open(path)
	if err != nil {
		return false, fmt.Errorf("failed to open project file: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		
		// SDK-style projects have <Project Sdk="..."> on the first meaningful line
		if strings.HasPrefix(line, "<Project") && strings.Contains(line, "Sdk=") {
			return true, nil
		}
		
		// Traditional projects start with XML declaration and have verbose project elements
		if strings.HasPrefix(line, "<Project") && !strings.Contains(line, "Sdk=") {
			return false, nil
		}
		
		// Skip comments and empty lines
		if strings.HasPrefix(line, "<!--") || line == "" || strings.HasPrefix(line, "<?xml") {
			continue
		}
	}

	if err := scanner.Err(); err != nil {
		return false, fmt.Errorf("failed to read project file: %w", err)
	}

	// Default to false if we can't determine
	return false, nil
}

// getFrameworkVersion attempts to extract the target framework version from a project file.
func (d *Detector) getFrameworkVersion(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open project file: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		
		// Look for TargetFramework or TargetFrameworkVersion
		if strings.Contains(line, "<TargetFramework>") {
			start := strings.Index(line, "<TargetFramework>") + len("<TargetFramework>")
			end := strings.Index(line[start:], "</TargetFramework>")
			if end > 0 {
				return line[start : start+end], nil
			}
		}
		
		if strings.Contains(line, "<TargetFrameworkVersion>") {
			start := strings.Index(line, "<TargetFrameworkVersion>") + len("<TargetFrameworkVersion>")
			end := strings.Index(line[start:], "</TargetFrameworkVersion>")
			if end > 0 {
				return line[start : start+end], nil
			}
		}
	}

	return "", fmt.Errorf("framework version not found")
}

// findProjectFiles finds all project files in a directory.
func (d *Detector) findProjectFiles(dirPath string) ([]string, error) {
	var projectFiles []string
	
	patterns := []string{"*.csproj", "*.vbproj", "*.fsproj"}
	
	for _, pattern := range patterns {
		files, err := d.findFilesByPattern(dirPath, pattern)
		if err != nil {
			return nil, err
		}
		projectFiles = append(projectFiles, files...)
	}
	
	return projectFiles, nil
}

// findFilesByPattern finds files matching a pattern in a directory.
func (d *Detector) findFilesByPattern(dirPath, pattern string) ([]string, error) {
	fullPattern := filepath.Join(dirPath, pattern)
	matches, err := filepath.Glob(fullPattern)
	if err != nil {
		return nil, fmt.Errorf("failed to glob pattern %s: %w", fullPattern, err)
	}
	return matches, nil
}

// getProjectTypeFromExtension determines project type from file extension.
func (d *Detector) getProjectTypeFromExtension(filePath string) ProjectType {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".csproj":
		return ProjectTypeCSharp
	case ".vbproj":
		return ProjectTypeVBNet
	case ".fsproj":
		return ProjectTypeFSharp
	case ".sln":
		return ProjectTypeSolution
	default:
		return ProjectTypeUnknown
	}
}