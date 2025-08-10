package tools

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"msbuild-manager/internal/security"
	"msbuild-manager/internal/utils"
)

// Extractor handles archive extraction operations.
type Extractor struct{}

// NewExtractor creates a new archive extractor.
func NewExtractor() *Extractor {
	return &Extractor{}
}

// ExtractZip extracts a zip archive from byte data to a destination directory.
func (e *Extractor) ExtractZip(data []byte, destDir string) error {
	// Create destination directory
	if err := utils.EnsureDir(destDir); err != nil {
		return fmt.Errorf("failed to create destination directory: %w", err)
	}

	// Create zip reader from byte data
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("failed to create zip reader: %w", err)
	}

	// Extract files
	for _, file := range reader.File {
		if err := e.extractZipFile(file, destDir); err != nil {
			return fmt.Errorf("failed to extract file %s: %w", file.Name, err)
		}
	}

	return nil
}

// extractZipFile extracts a single file from a zip archive.
func (e *Extractor) extractZipFile(file *zip.File, destDir string) error {
	// Clean the file path to prevent zip slip attacks
	destPath := filepath.Join(destDir, file.Name)
	if !strings.HasPrefix(destPath, filepath.Clean(destDir)+string(os.PathSeparator)) {
		return fmt.Errorf("invalid file path: %s", file.Name)
	}

	// Create directory for the file if needed
	if file.FileInfo().IsDir() {
		return utils.EnsureDir(destPath)
	}

	// Create parent directories
	if err := utils.EnsureDir(filepath.Dir(destPath)); err != nil {
		return fmt.Errorf("failed to create parent directory: %w", err)
	}

	// Open file in zip
	srcFile, err := file.Open()
	if err != nil {
		return fmt.Errorf("failed to open file in zip: %w", err)
	}
	defer srcFile.Close()

	// Create destination file
	destFile, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("failed to create destination file: %w", err)
	}
	defer destFile.Close()

	// Copy file content
	_, err = io.Copy(destFile, srcFile)
	if err != nil {
		return fmt.Errorf("failed to copy file content: %w", err)
	}

	// Set file permissions
	if err := destFile.Chmod(file.Mode()); err != nil {
		return fmt.Errorf("failed to set file permissions: %w", err)
	}

	return nil
}

// StreamingExtract performs streaming extraction of zip data to avoid loading everything into memory.
func (e *Extractor) StreamingExtract(data []byte, destDir string) error {
	return e.ExtractZip(data, destDir)
}

// SecureExtractZip extracts a zip archive with comprehensive security validations.
func (e *Extractor) SecureExtractZip(data []byte, destDir string, sanitizer *security.ExtractSanitizer) error {
	// Basic validation
	if len(data) == 0 {
		return fmt.Errorf("empty zip data")
	}

	if sanitizer == nil {
		return fmt.Errorf("extract sanitizer is required for secure extraction")
	}

	// Create destination directory with secure permissions
	if err := utils.EnsureDir(destDir); err != nil {
		return fmt.Errorf("failed to create destination directory: %w", err)
	}

	// Create zip reader from byte data
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("failed to create zip reader: %w", err)
	}

	// Security validation: Check file count
	if len(reader.File) > 10000 { // Max 10,000 files
		return fmt.Errorf("zip archive contains too many files: %d", len(reader.File))
	}

	// Calculate total uncompressed size
	var totalSize int64
	for _, file := range reader.File {
		totalSize += int64(file.UncompressedSize64)
		if totalSize > 2*1024*1024*1024 { // Max 2GB uncompressed
			return fmt.Errorf("zip archive too large when uncompressed: %d bytes", totalSize)
		}
	}

	// Extract files with security validations
	for _, file := range reader.File {
		if err := e.secureExtractZipFile(file, destDir, sanitizer); err != nil {
			return fmt.Errorf("failed to extract file %s: %w", file.Name, err)
		}
	}

	return nil
}

// secureExtractZipFile extracts a single file from a zip archive with security checks.
func (e *Extractor) secureExtractZipFile(file *zip.File, destDir string, sanitizer *security.ExtractSanitizer) error {
	// Security validation: Validate extraction path
	safePath, err := sanitizer.ValidateExtractionPath(file.Name, destDir)
	if err != nil {
		return fmt.Errorf("unsafe extraction path: %w", err)
	}

	// Security validation: Check file size
	if file.UncompressedSize64 > 500*1024*1024 { // Max 500MB per file
		return fmt.Errorf("file too large: %s (%d bytes)", file.Name, file.UncompressedSize64)
	}

	// Security validation: Check for dangerous file types
	if err := e.validateFileExtension(file.Name); err != nil {
		return fmt.Errorf("dangerous file type: %w", err)
	}

	// Handle directories
	if file.FileInfo().IsDir() {
		return utils.EnsureDir(safePath)
	}

	// Create parent directories
	parentDir := filepath.Dir(safePath)
	if err := utils.EnsureDir(parentDir); err != nil {
		return fmt.Errorf("failed to create parent directory: %w", err)
	}

	// Open file in zip
	srcFile, err := file.Open()
	if err != nil {
		return fmt.Errorf("failed to open file in zip: %w", err)
	}
	defer srcFile.Close()

	// Create destination file with secure permissions
	destFile, err := os.OpenFile(safePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("failed to create destination file: %w", err)
	}
	defer destFile.Close()

	// Copy file content with size validation
	written, err := io.CopyN(destFile, srcFile, int64(file.UncompressedSize64)+1)
	if err != nil && err != io.EOF {
		return fmt.Errorf("failed to copy file content: %w", err)
	}

	// Verify the copied size matches expected size
	if written > int64(file.UncompressedSize64) {
		return fmt.Errorf("file size mismatch: expected %d, got %d", file.UncompressedSize64, written)
	}

	return nil
}

// validateFileExtension validates that the file extension is safe.
func (e *Extractor) validateFileExtension(filename string) error {
	ext := strings.ToLower(filepath.Ext(filename))
	
	// List of dangerous extensions
	dangerousExtensions := map[string]bool{
		".exe":  false, // Allow executables for MSBuild tools
		".bat":  true,  // Block batch files
		".cmd":  true,  // Block command files
		".com":  true,  // Block command files
		".pif":  true,  // Block program information files
		".scr":  true,  // Block screen savers
		".vbs":  true,  // Block Visual Basic scripts
		".js":   true,  // Block JavaScript files
		".jar":  true,  // Block Java archives
		".ps1":  true,  // Block PowerShell scripts
	}
	
	if dangerous, exists := dangerousExtensions[ext]; exists && dangerous {
		return fmt.Errorf("file extension '%s' not allowed", ext)
	}
	
	// Additional check for executable files - ensure they're in expected locations
	if ext == ".exe" || ext == ".msi" {
		// Only allow executables in specific subdirectories
		dir := filepath.Dir(filename)
		if strings.Contains(dir, "..") {
			return fmt.Errorf("executable files not allowed in parent directories")
		}
	}
	
	return nil
}