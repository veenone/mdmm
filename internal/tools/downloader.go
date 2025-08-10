package tools

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"msbuild-manager/internal/ui"
	"msbuild-manager/internal/utils"
)

// Downloader handles downloading and extracting tools from Microsoft sources.
type Downloader struct {
	httpClient *http.Client
	detector   *Detector
}

// NewDownloader creates a new tool downloader.
func NewDownloader() *Downloader {
	return &Downloader{
		httpClient: utils.RetryableHTTPClient(utils.DefaultRetryConfig()),
		detector:   NewDetector(),
	}
}

// DownloadFromMicrosoft downloads a tool directly from Microsoft sources.
func (d *Downloader) DownloadFromMicrosoft(tool, version string) error {
	var url string
	var err error

	switch tool {
	case "msbuild":
		url, err = d.getMSBuildDownloadURL(version)
	case "netframework":
		url, err = d.getNetFrameworkDownloadURL(version)
	case "net", "dotnet":
		url, err = d.getModernDotNetDownloadURL(version)
	default:
		return fmt.Errorf("unsupported tool: %s", tool)
	}

	if err != nil {
		return fmt.Errorf("failed to get download URL: %w", err)
	}

	// Download with progress reporting
	data, err := d.downloadWithProgress(url, map[string]string{})
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}

	// Determine file type and save appropriately
	fileType := d.detectFileType(data, url)
	filename := d.getFilenameFromURL(url, fileType)
	
	// Create tools directory
	toolDir := filepath.Join("tools", tool, version)
	if err := utils.EnsureDir(toolDir); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	filePath := filepath.Join(toolDir, filename)
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return fmt.Errorf("failed to save file: %w", err)
	}

	// Extract if it's a zip file
	if fileType == "zip" {
		if err := d.extractZip(data, toolDir); err != nil {
			return fmt.Errorf("failed to extract: %w", err)
		}
	}

	return nil
}

// downloadWithProgress downloads data with progress reporting.
func (d *Downloader) downloadWithProgress(url string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed with status: %d", resp.StatusCode)
	}

	// Create progress reporter
	reporter := ui.NewConsoleProgressReporter()
	defer reporter.Done()

	// Create progress reader
	contentLength := resp.ContentLength
	progressReader := &progressReader{
		reader:   resp.Body,
		reporter: reporter,
		total:    contentLength,
	}

	data, err := io.ReadAll(progressReader)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	return data, nil
}

// progressReader wraps an io.Reader to report download progress.
type progressReader struct {
	reader     io.Reader
	reporter   ui.ProgressReporter
	downloaded int64
	total      int64
}

func (pr *progressReader) Read(p []byte) (n int, err error) {
	n, err = pr.reader.Read(p)
	pr.downloaded += int64(n)
	pr.reporter.Report(pr.downloaded, pr.total)
	return n, err
}

// detectFileType determines the file type based on content and URL.
func (d *Downloader) detectFileType(data []byte, url string) string {
	// Check magic bytes
	if len(data) >= 4 && string(data[:4]) == "PK\x03\x04" {
		return "zip"
	}
	if len(data) >= 2 && string(data[:2]) == "MZ" {
		return "exe"
	}

	// Check URL extension
	if strings.HasSuffix(url, ".zip") {
		return "zip"
	}
	if strings.HasSuffix(url, ".exe") {
		return "exe"
	}
	if strings.HasSuffix(url, ".nupkg") {
		return "nupkg"
	}

	return "unknown"
}

// getFilenameFromURL extracts filename from URL or generates one based on file type.
func (d *Downloader) getFilenameFromURL(url, fileType string) string {
	parts := strings.Split(url, "/")
	if len(parts) > 0 {
		filename := parts[len(parts)-1]
		if filename != "" && !strings.Contains(filename, "?") {
			return filename
		}
	}

	// Generate filename based on type
	switch fileType {
	case "zip":
		return "download.zip"
	case "exe":
		return "installer.exe"
	case "nupkg":
		return "package.nupkg"
	default:
		return "download.bin"
	}
}

// getMSBuildDownloadURL gets download URL for MSBuild (placeholder implementation).
func (d *Downloader) getMSBuildDownloadURL(version string) (string, error) {
	return d.detector.getMSBuildDownloadURL(version)
}

// getNetFrameworkDownloadURL gets download URL for .NET Framework.
func (d *Downloader) getNetFrameworkDownloadURL(version string) (string, error) {
	return d.detector.getNetFrameworkDownloadURL(version)
}

// getModernDotNetDownloadURL gets download URL for modern .NET.
func (d *Downloader) getModernDotNetDownloadURL(version string) (string, error) {
	return d.detector.getModernDotNetDownloadURL(version)
}

// extractZip extracts zip data to a destination directory.
func (d *Downloader) extractZip(data []byte, destDir string) error {
	extractor := NewExtractor()
	return extractor.ExtractZip(data, destDir)
}