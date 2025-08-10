package commands

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"msbuild-manager/internal/ui"
	"msbuild-manager/internal/utils"
)

// HandleSelfInstall handles the self-install/setup command.
func HandleSelfInstall(uiManager *ui.UI) error {
	uiManager.Section("Self-Installation Setup")
	
	// Get current executable path
	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to get executable path: %w", err)
	}
	
	uiManager.Info("Current executable: %s", execPath)
	
	// Determine target directory based on OS
	var targetDir string
	var pathVar string
	
	switch runtime.GOOS {
	case "windows":
		targetDir = filepath.Join(os.Getenv("LOCALAPPDATA"), "mdmm")
		pathVar = "PATH"
	case "linux", "darwin":
		targetDir = "/usr/local/bin"
		pathVar = "PATH"
	default:
		return fmt.Errorf("unsupported operating system: %s", runtime.GOOS)
	}
	
	uiManager.Progress("Target installation directory: %s", targetDir)
	
	// Create target directory if it doesn't exist
	if err := utils.EnsureDir(targetDir); err != nil {
		return fmt.Errorf("failed to create target directory: %w", err)
	}
	
	// Copy executable to target directory
	targetPath := filepath.Join(targetDir, "mdmm"+getExecutableExtension())
	if err := copyFile(execPath, targetPath); err != nil {
		return fmt.Errorf("failed to copy executable: %w", err)
	}
	
	uiManager.Success("Executable copied to: %s", targetPath)
	
	// Add to PATH if not already there
	if err := ensureInPath(targetDir, pathVar, uiManager); err != nil {
		uiManager.Warning("Failed to add to PATH automatically: %v", err)
		uiManager.Info("Please manually add %s to your %s environment variable", targetDir, pathVar)
	}
	
	uiManager.Success("Self-installation completed successfully!")
	uiManager.Info("You can now run 'mdmm' from anywhere in your terminal")
	
	return nil
}

// copyFile copies a file from src to dst.
func copyFile(src, dst string) error {
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceFile.Close()
	
	destFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer destFile.Close()
	
	if _, err := destFile.ReadFrom(sourceFile); err != nil {
		return err
	}
	
	// Copy permissions
	if info, err := sourceFile.Stat(); err == nil {
		if err := destFile.Chmod(info.Mode()); err != nil {
			return err
		}
	}
	
	return nil
}

// ensureInPath ensures the given directory is in the PATH environment variable.
func ensureInPath(dir, pathVar string, uiManager *ui.UI) error {
	// Get current PATH
	currentPath := os.Getenv(pathVar)
	pathSeparator := getPathSeparator()
	
	// Check if directory is already in PATH
	pathDirs := strings.Split(currentPath, pathSeparator)
	for _, pathDir := range pathDirs {
		if strings.EqualFold(pathDir, dir) {
			uiManager.Info("Directory already in %s", pathVar)
			return nil
		}
	}
	
	// Add directory to PATH
	newPath := currentPath + pathSeparator + dir
	
	if runtime.GOOS == "windows" {
		// On Windows, try to set the user environment variable permanently
		return setWindowsUserPath(newPath, uiManager)
	}
	
	// On Unix-like systems, provide instructions for manual setup
	uiManager.Info("To make this permanent, add the following to your shell profile:")
	uiManager.Info("export %s=\"%s\"", pathVar, newPath)
	
	return nil
}

// setWindowsUserPath sets the PATH environment variable for the current user on Windows.
func setWindowsUserPath(newPath string, uiManager *ui.UI) error {
	cmd := exec.Command("setx", "PATH", newPath)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to set PATH: %w", err)
	}
	
	uiManager.Success("PATH updated successfully")
	uiManager.Info("Please restart your terminal for changes to take effect")
	
	return nil
}

// getExecutableExtension returns the appropriate executable extension for the current OS.
func getExecutableExtension() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// getPathSeparator returns the appropriate PATH separator for the current OS.
func getPathSeparator() string {
	if runtime.GOOS == "windows" {
		return ";"
	}
	return ":"
}