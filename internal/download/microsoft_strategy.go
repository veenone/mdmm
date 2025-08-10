package download

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"msbuild-manager/internal/config"
	"msbuild-manager/internal/security"
	"msbuild-manager/internal/tools"
	"msbuild-manager/internal/utils"
)

// DownloadCacheEntry represents a cached download entry.
type DownloadCacheEntry struct {
	URL         string    `json:"url"`
	FilePath    string    `json:"file_path"`
	Checksum    string    `json:"checksum"`
	Size        int64     `json:"size"`
	ContentType string    `json:"content_type"`
	Timestamp   time.Time `json:"timestamp"`
}

// MicrosoftStrategy implements download strategy using direct Microsoft downloads.
type MicrosoftStrategy struct {
	detector            *tools.Detector
	httpClient          *http.Client
	config              *config.Config
	cache               map[string]*DownloadCacheEntry
	cacheMutex          sync.RWMutex
	retryConfig         utils.RetryConfig
	
	// Security components
	urlValidator        *security.URLValidator
	pathValidator       *security.PathValidator
	contentValidator    *security.ContentTypeValidator
	headerValidator     *security.HeaderValidator
	checksumVerifier    *security.ChecksumVerifier
	integrityValidator  *security.IntegrityValidator
	auditLogger         *security.AuditLogger
	rateLimiter         *security.RateLimiter
	concurrencyLimiter  *security.ConcurrencyLimiter
	bandwidthLimiter    *security.BandwidthLimiter
	securityConfig      *security.SecurityConfig
}

// NewMicrosoftStrategy creates a new Microsoft direct download strategy.
func NewMicrosoftStrategy(cfg *config.Config) *MicrosoftStrategy {
	timeout := time.Duration(cfg.Microsoft.APITimeout) * time.Second
	
	// Initialize security components
	securityConfig := security.DefaultSecurityConfig()
	auditConfig := security.DefaultAuditConfig()
	auditLogger, err := security.NewAuditLogger(auditConfig)
	if err != nil {
		// Log error but don't fail - create a no-op logger
		fmt.Printf("Warning: Failed to initialize audit logger: %v\n", err)
		auditLogger = nil
	}
	
	// Create secure HTTP client
	httpClient := security.NewSecureHTTPClient(timeout)
	
	// Wrap with HTTPS-only transport
	httpClient = security.WrapWithHTTPSOnly(httpClient)
	
	// Initialize validators
	urlValidator := security.NewURLValidator()
	pathValidator := security.NewPathValidator()
	contentValidator := security.NewContentTypeValidator()
	headerValidator := security.NewHeaderValidator()
	checksumVerifier := security.NewChecksumVerifier(security.SHA256)
	integrityValidator := security.NewIntegrityValidator(true) // Enable signature checking
	
	// Initialize rate limiters
	rateLimitConfig := security.DefaultRateLimitConfig()
	rateLimiter := security.NewRateLimiter(rateLimitConfig, auditLogger)
	concurrencyLimiter := security.NewConcurrencyLimiter(rateLimitConfig.MaxConcurrentDownloads, auditLogger)
	
	bandwidthConfig := security.DefaultBandwidthLimitConfig()
	bandwidthLimiter := security.NewBandwidthLimiter(bandwidthConfig, auditLogger)
	
	return &MicrosoftStrategy{
		detector:           tools.NewDetector(),
		httpClient:         httpClient,
		config:             cfg,
		cache:              make(map[string]*DownloadCacheEntry),
		retryConfig:        utils.DefaultRetryConfig(),
		
		// Security components
		urlValidator:       urlValidator,
		pathValidator:      pathValidator,
		contentValidator:   contentValidator,
		headerValidator:    headerValidator,
		checksumVerifier:   checksumVerifier,
		integrityValidator: integrityValidator,
		auditLogger:        auditLogger,
		rateLimiter:        rateLimiter,
		concurrencyLimiter: concurrencyLimiter,
		bandwidthLimiter:   bandwidthLimiter,
		securityConfig:     securityConfig,
	}
}

// Download downloads the specified tool and version directly from Microsoft.
func (ms *MicrosoftStrategy) Download(ctx context.Context, req *DownloadRequest) (*DownloadResponse, error) {
	startTime := time.Now()
	clientIP := security.GetClientIP(ctx)
	
	// Security validation: Rate limiting
	if ms.rateLimiter != nil {
		if err := ms.rateLimiter.CheckRateLimit(ctx, clientIP, "download"); err != nil {
			return nil, fmt.Errorf("rate limit exceeded: %w", err)
		}
	}
	
	// Security validation: Concurrency limiting
	if ms.concurrencyLimiter != nil {
		if err := ms.concurrencyLimiter.AcquireSlot(ctx, clientIP, "download"); err != nil {
			return nil, fmt.Errorf("concurrency limit exceeded: %w", err)
		}
		defer ms.concurrencyLimiter.ReleaseSlot(clientIP, "download")
	}
	
	// Security validation: Input validation
	if err := ms.validateDownloadRequest(req); err != nil {
		if ms.auditLogger != nil {
			ms.auditLogger.LogSecurityViolation(ctx, "download", "invalid_request", 
				fmt.Sprintf("%s-%s", req.Tool, req.Version),
				fmt.Sprintf("Invalid download request: %v", err),
				map[string]interface{}{
					"tool": req.Tool,
					"version": req.Version,
					"client_ip": clientIP,
				})
		}
		return nil, fmt.Errorf("invalid download request: %w", err)
	}
	
	// Generate cache key
	cacheKey := fmt.Sprintf("%s-%s", req.Tool, req.Version)
	
	// Start audit logging
	var auditEventID string
	if ms.auditLogger != nil {
		downloadURL, _ := ms.getDownloadURL(req.Tool, req.Version)
		auditEventID = ms.auditLogger.LogDownloadAttempt(ctx, req.Tool, req.Version, "microsoft", downloadURL)
	}
	
	// Check cache first
	if cached := ms.getCachedDownload(cacheKey); cached != nil {
		if ms.isCacheValid(cached) {
			data, err := os.ReadFile(cached.FilePath)
			if err == nil {
				return &DownloadResponse{
					Data:        data,
					ContentType: cached.ContentType,
					Filename:    filepath.Base(cached.FilePath),
					Size:        cached.Size,
					Metadata: map[string]string{
						"source":     "microsoft-cache",
						"url":        cached.URL,
						"cache_path": cached.FilePath,
						"checksum":   cached.Checksum,
					},
				}, nil
			}
			// Cache file missing, remove entry
			ms.removeCacheEntry(cacheKey)
		}
	}

	downloadURL, err := ms.getDownloadURL(req.Tool, req.Version)
	if err != nil {
		if ms.auditLogger != nil && auditEventID != "" {
			ms.auditLogger.LogDownloadFailure(ctx, auditEventID, time.Since(startTime), err)
		}
		return nil, fmt.Errorf("failed to get download URL: %w", err)
	}

	// Security validation: URL validation
	if ms.urlValidator != nil {
		if _, err := ms.urlValidator.ValidateURL(downloadURL); err != nil {
			if ms.auditLogger != nil && auditEventID != "" {
				ms.auditLogger.LogDownloadFailure(ctx, auditEventID, time.Since(startTime), err)
			}
			return nil, fmt.Errorf("invalid download URL: %w", err)
		}
	}

	var resp *DownloadResponse
	
	// Execute download with retry logic
	err = utils.ExecuteWithRetry(ms.retryConfig, func() error {
		var downloadErr error
		resp, downloadErr = ms.performDownload(ctx, downloadURL, req)
		return downloadErr
	})
	
	if err != nil {
		if ms.auditLogger != nil && auditEventID != "" {
			ms.auditLogger.LogDownloadFailure(ctx, auditEventID, time.Since(startTime), err)
		}
		return nil, fmt.Errorf("download failed after retries: %w", err)
	}

	// Security validation: Content integrity
	if resp != nil {
		if err := ms.validateDownloadResponse(ctx, resp, req.Tool, req.Version); err != nil {
			if ms.auditLogger != nil && auditEventID != "" {
				ms.auditLogger.LogDownloadFailure(ctx, auditEventID, time.Since(startTime), err)
			}
			return nil, fmt.Errorf("download validation failed: %w", err)
		}

		// Record bandwidth usage
		if ms.bandwidthLimiter != nil {
			ms.bandwidthLimiter.RecordBandwidthUsage(clientIP, resp.Size)
		}
	}

	// Cache successful download
	if err := ms.cacheDownload(cacheKey, downloadURL, resp); err != nil {
		// Log error but don't fail the download
		if ms.auditLogger != nil {
			ms.auditLogger.LogCacheOperation(ctx, "cache_store_failed", cacheKey, false,
				map[string]interface{}{
					"error": err.Error(),
				})
		}
	}

	// Log successful download
	if ms.auditLogger != nil && auditEventID != "" {
		checksum := ""
		if resp != nil && resp.Metadata != nil {
			checksum = resp.Metadata["checksum"]
		}
		ms.auditLogger.LogDownloadSuccess(ctx, auditEventID, time.Since(startTime), resp.Size, checksum)
	}

	return resp, nil
}

// DownloadWithProgress downloads with progress reporting.
func (ms *MicrosoftStrategy) DownloadWithProgress(ctx context.Context, req *DownloadRequest, callback ProgressCallback) (*DownloadResponse, error) {
	// Generate cache key
	cacheKey := fmt.Sprintf("%s-%s", req.Tool, req.Version)
	
	// Check cache first
	if cached := ms.getCachedDownload(cacheKey); cached != nil {
		if ms.isCacheValid(cached) {
			data, err := os.ReadFile(cached.FilePath)
			if err == nil {
				// Report full progress immediately for cached downloads
				if callback != nil {
					callback(cached.Size, cached.Size)
				}
				return &DownloadResponse{
					Data:        data,
					ContentType: cached.ContentType,
					Filename:    filepath.Base(cached.FilePath),
					Size:        cached.Size,
					Metadata: map[string]string{
						"source":     "microsoft-cache",
						"url":        cached.URL,
						"cache_path": cached.FilePath,
						"checksum":   cached.Checksum,
					},
				}, nil
			}
			// Cache file missing, remove entry
			ms.removeCacheEntry(cacheKey)
		}
	}

	downloadURL, err := ms.getDownloadURL(req.Tool, req.Version)
	if err != nil {
		return nil, fmt.Errorf("failed to get download URL: %w", err)
	}

	var resp *DownloadResponse
	
	// Execute download with retry logic and progress reporting
	err = utils.ExecuteWithRetry(ms.retryConfig, func() error {
		var downloadErr error
		resp, downloadErr = ms.performDownloadWithProgress(ctx, downloadURL, req, callback)
		return downloadErr
	})
	
	if err != nil {
		return nil, fmt.Errorf("download failed after retries: %w", err)
	}

	// Cache successful download
	if err := ms.cacheDownload(cacheKey, downloadURL, resp); err != nil {
		// Log error but don't fail the download
		fmt.Printf("Warning: failed to cache download: %v\n", err)
	}

	return resp, nil
}

// DownloadStream returns a reader for streaming download.
func (ms *MicrosoftStrategy) DownloadStream(ctx context.Context, req *DownloadRequest) (io.ReadCloser, int64, error) {
	downloadURL, err := ms.getDownloadURL(req.Tool, req.Version)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get download URL: %w", err)
	}

	// Create HTTP request with context
	httpReq, err := http.NewRequestWithContext(ctx, "GET", downloadURL, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	ms.setRequestHeaders(httpReq, req.Headers)

	// Execute request with retry logic
	var resp *http.Response
	err = utils.ExecuteWithRetry(ms.retryConfig, func() error {
		var reqErr error
		resp, reqErr = ms.httpClient.Do(httpReq)
		if reqErr != nil {
			return reqErr
		}
		
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return fmt.Errorf("download failed with status: %d", resp.StatusCode)
		}
		
		// Validate content length
		if resp.ContentLength > ms.config.Microsoft.MaxFileSize {
			resp.Body.Close()
			return fmt.Errorf("file too large: %d bytes exceeds limit of %d bytes", 
				resp.ContentLength, ms.config.Microsoft.MaxFileSize)
		}
		
		return nil
	})
	
	if err != nil {
		return nil, 0, fmt.Errorf("stream download failed after retries: %w", err)
	}

	return resp.Body, resp.ContentLength, nil
}

// IsAvailable checks if the tool and version are available from Microsoft.
func (ms *MicrosoftStrategy) IsAvailable(ctx context.Context, tool, version string) (bool, error) {
	if err := ms.detector.TestDownloadURL(tool, version); err != nil {
		return false, nil // URL test failed, assume not available
	}
	return true, nil
}

// ListVersions lists available versions for a tool from Microsoft.
func (ms *MicrosoftStrategy) ListVersions(ctx context.Context, tool string) ([]string, error) {
	var versions []string
	var err error

	switch tool {
	case "msbuild":
		versions, err = ms.detector.DetectMSBuildVersions()
	case "netframework":
		versions, err = ms.detector.DetectNetFrameworkVersions()
	case "net", "dotnet":
		versions, err = ms.detector.DetectModernDotNetVersions()
	default:
		return nil, fmt.Errorf("unsupported tool: %s", tool)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to detect %s versions: %w", tool, err)
	}

	return utils.RemoveDuplicateVersions(versions), nil
}

// GetInfo returns information about this download source.
func (ms *MicrosoftStrategy) GetInfo() StrategyInfo {
	return StrategyInfo{
		Name:        "microsoft",
		Description: "Direct Microsoft Downloads",
		Priority:    200, // Higher priority than Nexus for auto mode
		SupportedTools: []string{"msbuild", "dotnet", "netframework", "net"},
	}
}

// getDownloadURL gets the download URL for a tool and version.
func (ms *MicrosoftStrategy) getDownloadURL(tool, version string) (string, error) {
	switch tool {
	case "msbuild":
		return ms.detector.GetMSBuildDownloadURL(version)
	case "netframework":
		return ms.detector.GetNetFrameworkDownloadURL(version)
	case "net", "dotnet":
		return ms.detector.GetModernDotNetDownloadURL(version)
	default:
		return "", fmt.Errorf("unsupported tool: %s", tool)
	}
}

// setRequestHeaders sets HTTP headers for the request.
func (ms *MicrosoftStrategy) setRequestHeaders(req *http.Request, customHeaders map[string]string) {
	// Set default headers
	req.Header.Set("User-Agent", ms.config.Microsoft.UserAgent)
	
	// Set configured headers
	for key, value := range ms.config.Microsoft.Headers {
		req.Header.Set(key, value)
	}
	
	// Set custom headers (these override configured headers)
	for key, value := range customHeaders {
		req.Header.Set(key, value)
	}
}

// detectFileType determines the file type based on content, URL, and content type.
func (ms *MicrosoftStrategy) detectFileType(data []byte, url, contentType string) string {
	// Check magic bytes first
	if len(data) >= 4 && string(data[:4]) == "PK\x03\x04" {
		return "zip"
	}
	if len(data) >= 2 && string(data[:2]) == "MZ" {
		return "exe"
	}

	// Check content type
	if strings.Contains(contentType, "application/zip") {
		return "zip"
	}
	if strings.Contains(contentType, "application/octet-stream") {
		// Check URL extension for octet-stream
		if strings.HasSuffix(url, ".exe") {
			return "exe"
		}
		if strings.HasSuffix(url, ".zip") {
			return "zip"
		}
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

// getFilename generates an appropriate filename.
func (ms *MicrosoftStrategy) getFilename(url, fileType, tool, version string) string {
	// Extract filename from URL
	parts := strings.Split(url, "/")
	if len(parts) > 0 {
		filename := parts[len(parts)-1]
		// Remove query parameters
		if queryIdx := strings.Index(filename, "?"); queryIdx > 0 {
			filename = filename[:queryIdx]
		}
		if filename != "" && strings.Contains(filename, ".") {
			return filename
		}
	}

	// Generate filename based on tool, version, and type
	switch fileType {
	case "zip":
		return fmt.Sprintf("%s-%s.zip", tool, version)
	case "exe":
		return fmt.Sprintf("%s-%s.exe", tool, version)
	case "nupkg":
		return fmt.Sprintf("%s.%s.nupkg", tool, version)
	default:
		return fmt.Sprintf("%s-%s.bin", tool, version)
	}
}

// progressReader wraps an io.Reader to report download progress.
type progressReader struct {
	reader     io.Reader
	callback   ProgressCallback
	downloaded int64
	total      int64
}

func (pr *progressReader) Read(p []byte) (n int, err error) {
	n, err = pr.reader.Read(p)
	pr.downloaded += int64(n)
	if pr.callback != nil {
		pr.callback(pr.downloaded, pr.total)
	}
	return n, err
}

// performDownload executes the actual HTTP download without retry logic.
func (ms *MicrosoftStrategy) performDownload(ctx context.Context, downloadURL string, req *DownloadRequest) (*DownloadResponse, error) {
	// Create HTTP request with context
	httpReq, err := http.NewRequestWithContext(ctx, "GET", downloadURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	ms.setRequestHeaders(httpReq, req.Headers)

	// Execute request
	resp, err := ms.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	// Validate response
	if err := ms.validateResponse(resp); err != nil {
		return nil, err
	}

	// Read response with streaming for large files
	data, err := ms.readResponseBody(resp.Body, resp.ContentLength)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Determine file type and filename
	contentType := resp.Header.Get("Content-Type")
	fileType := ms.detectFileType(data, downloadURL, contentType)
	filename := ms.getFilename(downloadURL, fileType, req.Tool, req.Version)

	return &DownloadResponse{
		Data:        data,
		ContentType: contentType,
		Filename:    filename,
		Size:        int64(len(data)),
		Metadata: map[string]string{
			"source":       "microsoft",
			"url":          downloadURL,
			"file_type":    fileType,
			"actual_size":  strconv.FormatInt(int64(len(data)), 10),
			"content_size": strconv.FormatInt(resp.ContentLength, 10),
		},
	}, nil
}

// performDownloadWithProgress executes the actual HTTP download with progress reporting.
func (ms *MicrosoftStrategy) performDownloadWithProgress(ctx context.Context, downloadURL string, req *DownloadRequest, callback ProgressCallback) (*DownloadResponse, error) {
	// Create HTTP request with context
	httpReq, err := http.NewRequestWithContext(ctx, "GET", downloadURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	ms.setRequestHeaders(httpReq, req.Headers)

	// Execute request
	resp, err := ms.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	// Validate response
	if err := ms.validateResponse(resp); err != nil {
		return nil, err
	}

	// Create progress reader
	progressReader := &progressReader{
		reader:   resp.Body,
		callback: callback,
		total:    resp.ContentLength,
	}

	// Read with progress reporting
	data, err := ms.readResponseBody(progressReader, resp.ContentLength)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Final progress report
	if callback != nil {
		callback(int64(len(data)), resp.ContentLength)
	}

	// Determine file type and filename
	contentType := resp.Header.Get("Content-Type")
	fileType := ms.detectFileType(data, downloadURL, contentType)
	filename := ms.getFilename(downloadURL, fileType, req.Tool, req.Version)

	return &DownloadResponse{
		Data:        data,
		ContentType: contentType,
		Filename:    filename,
		Size:        int64(len(data)),
		Metadata: map[string]string{
			"source":       "microsoft",
			"url":          downloadURL,
			"file_type":    fileType,
			"actual_size":  strconv.FormatInt(int64(len(data)), 10),
			"content_size": strconv.FormatInt(resp.ContentLength, 10),
		},
	}, nil
}

// validateResponse validates the HTTP response.
func (ms *MicrosoftStrategy) validateResponse(resp *http.Response) error {
	// Check status code
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed with status: %d %s", resp.StatusCode, resp.Status)
	}

	// Check content length
	if resp.ContentLength < 0 {
		return fmt.Errorf("unknown content length - cannot validate file size")
	}

	// Check file size limits
	if resp.ContentLength > ms.config.Microsoft.MaxFileSize {
		return fmt.Errorf("file too large: %d bytes exceeds limit of %d bytes", 
			resp.ContentLength, ms.config.Microsoft.MaxFileSize)
	}

	// Validate content type if available
	contentType := resp.Header.Get("Content-Type")
	if contentType != "" && !ms.isValidContentType(contentType) {
		return fmt.Errorf("unexpected content type: %s", contentType)
	}

	return nil
}

// isValidContentType checks if the content type is valid for tool downloads.
func (ms *MicrosoftStrategy) isValidContentType(contentType string) bool {
	validTypes := []string{
		"application/zip",
		"application/x-zip-compressed",
		"application/octet-stream",
		"application/x-msdownload",
		"binary/octet-stream",
	}
	
	for _, validType := range validTypes {
		if strings.Contains(strings.ToLower(contentType), validType) {
			return true
		}
	}
	
	return false
}

// readResponseBody reads the response body with memory-efficient streaming for large files.
func (ms *MicrosoftStrategy) readResponseBody(reader io.Reader, contentLength int64) ([]byte, error) {
	// For small files (< 10MB), read directly
	if contentLength > 0 && contentLength < 10*1024*1024 {
		return io.ReadAll(reader)
	}
	
	// For larger files, use buffered reading to manage memory
	var data []byte
	buffer := make([]byte, 64*1024) // 64KB buffer
	
	for {
		n, err := reader.Read(buffer)
		if n > 0 {
			data = append(data, buffer[:n]...)
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
	}
	
	return data, nil
}

// Cache management methods

// getCachedDownload retrieves a cached download entry.
func (ms *MicrosoftStrategy) getCachedDownload(cacheKey string) *DownloadCacheEntry {
	ms.cacheMutex.RLock()
	defer ms.cacheMutex.RUnlock()
	
	return ms.cache[cacheKey]
}

// isCacheValid checks if a cache entry is still valid.
func (ms *MicrosoftStrategy) isCacheValid(entry *DownloadCacheEntry) bool {
	// Check if file exists
	if _, err := os.Stat(entry.FilePath); os.IsNotExist(err) {
		return false
	}
	
	// Check if cache is not too old (24 hours)
	if time.Since(entry.Timestamp) > 24*time.Hour {
		return false
	}
	
	// Verify file size
	if fileInfo, err := os.Stat(entry.FilePath); err == nil {
		if fileInfo.Size() != entry.Size {
			return false
		}
	} else {
		return false
	}
	
	// Verify checksum
	if entry.Checksum != "" {
		if checksum, err := ms.calculateFileChecksum(entry.FilePath); err == nil {
			return checksum == entry.Checksum
		}
	}
	
	return true
}

// cacheDownload caches a successful download.
func (ms *MicrosoftStrategy) cacheDownload(cacheKey, downloadURL string, resp *DownloadResponse) error {
	// Create cache directory
	cacheDir := filepath.Join(os.TempDir(), "msbuild-manager-cache")
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return fmt.Errorf("failed to create cache directory: %w", err)
	}
	
	// Generate cache file path
	cacheFileName := fmt.Sprintf("%s-%s", cacheKey, resp.Filename)
	cacheFilePath := filepath.Join(cacheDir, cacheFileName)
	
	// Save to cache file
	if err := os.WriteFile(cacheFilePath, resp.Data, 0644); err != nil {
		return fmt.Errorf("failed to write cache file: %w", err)
	}
	
	// Calculate checksum
	checksum := ms.calculateDataChecksum(resp.Data)
	
	// Store cache entry
	entry := &DownloadCacheEntry{
		URL:         downloadURL,
		FilePath:    cacheFilePath,
		Checksum:    checksum,
		Size:        resp.Size,
		ContentType: resp.ContentType,
		Timestamp:   time.Now(),
	}
	
	ms.cacheMutex.Lock()
	ms.cache[cacheKey] = entry
	ms.cacheMutex.Unlock()
	
	return nil
}

// removeCacheEntry removes a cache entry.
func (ms *MicrosoftStrategy) removeCacheEntry(cacheKey string) {
	ms.cacheMutex.Lock()
	defer ms.cacheMutex.Unlock()
	
	if entry, exists := ms.cache[cacheKey]; exists {
		// Remove file if it exists
		os.Remove(entry.FilePath)
		// Remove from cache map
		delete(ms.cache, cacheKey)
	}
}

// calculateDataChecksum calculates SHA256 checksum of data.
func (ms *MicrosoftStrategy) calculateDataChecksum(data []byte) string {
	hash := sha256.Sum256(data)
	return fmt.Sprintf("%x", hash)
}

// calculateFileChecksum calculates SHA256 checksum of a file.
func (ms *MicrosoftStrategy) calculateFileChecksum(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()
	
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

// validateDownloadRequest validates a download request for security.
func (ms *MicrosoftStrategy) validateDownloadRequest(req *DownloadRequest) error {
	if req == nil {
		return fmt.Errorf("download request is nil")
	}
	
	// Validate tool name
	validTools := map[string]bool{
		"msbuild":      true,
		"dotnet":       true,
		"netframework": true,
		"net":          true,
	}
	
	if !validTools[req.Tool] {
		return fmt.Errorf("invalid tool: %s", req.Tool)
	}
	
	// Validate version format (basic validation)
	if req.Version == "" {
		return fmt.Errorf("version cannot be empty")
	}
	
	if len(req.Version) > 50 {
		return fmt.Errorf("version too long: %d characters", len(req.Version))
	}
	
	// Validate headers if present
	if ms.headerValidator != nil && req.Headers != nil {
		if err := ms.headerValidator.ValidateHeaders(req.Headers); err != nil {
			return fmt.Errorf("invalid headers: %w", err)
		}
	}
	
	return nil
}

// validateDownloadResponse validates a download response for security and integrity.
func (ms *MicrosoftStrategy) validateDownloadResponse(ctx context.Context, resp *DownloadResponse, tool, version string) error {
	if resp == nil {
		return fmt.Errorf("download response is nil")
	}
	
	// Validate content type
	if ms.contentValidator != nil {
		if err := ms.contentValidator.ValidateContentType(resp.ContentType); err != nil {
			return fmt.Errorf("invalid content type: %w", err)
		}
	}
	
	// Validate file size
	if resp.Size <= 0 {
		return fmt.Errorf("invalid file size: %d", resp.Size)
	}
	
	if resp.Size > ms.config.Microsoft.MaxFileSize {
		return fmt.Errorf("file too large: %d bytes exceeds limit of %d bytes", 
			resp.Size, ms.config.Microsoft.MaxFileSize)
	}
	
	// Validate filename
	if ms.pathValidator != nil {
		if _, err := ms.pathValidator.SanitizeFilename(resp.Filename); err != nil {
			return fmt.Errorf("invalid filename: %w", err)
		}
	}
	
	// Validate data integrity
	if len(resp.Data) != int(resp.Size) {
		return fmt.Errorf("data size mismatch: expected %d, got %d", resp.Size, len(resp.Data))
	}
	
	// Calculate and store checksum
	if ms.checksumVerifier != nil {
		checksum, err := ms.checksumVerifier.CalculateChecksum(resp.Data)
		if err != nil {
			return fmt.Errorf("failed to calculate checksum: %w", err)
		}
		
		if resp.Metadata == nil {
			resp.Metadata = make(map[string]string)
		}
		resp.Metadata["checksum"] = checksum
		resp.Metadata["checksum_algorithm"] = string(security.SHA256)
	}
	
	// Validate file type detection
	fileType := ms.detectFileType(resp.Data, "", resp.ContentType)
	if fileType == "unknown" {
		return fmt.Errorf("unknown file type for download")
	}
	
	resp.Metadata["file_type"] = fileType
	
	return nil
}

// performSecureDownload executes a download with comprehensive security validations.
func (ms *MicrosoftStrategy) performSecureDownload(ctx context.Context, downloadURL string, req *DownloadRequest) (*DownloadResponse, error) {
	clientIP := security.GetClientIP(ctx)
	
	// Check bandwidth limits before starting download
	if ms.bandwidthLimiter != nil {
		// Estimate download size (we'll validate actual size later)
		estimatedSize := int64(100 * 1024 * 1024) // 100MB estimate
		if err := ms.bandwidthLimiter.CheckBandwidthLimit(ctx, clientIP, estimatedSize); err != nil {
			return nil, fmt.Errorf("bandwidth limit check failed: %w", err)
		}
	}
	
	// Perform the download
	return ms.performDownload(ctx, downloadURL, req)
}