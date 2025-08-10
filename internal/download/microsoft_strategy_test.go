package download

import (
	"bytes"
	"io"
	"testing"

	"msbuild-manager/internal/config"
)

// TestMicrosoftStrategyCreation tests the creation of Microsoft strategy.
func TestMicrosoftStrategyCreation(t *testing.T) {
	cfg := createTestConfig()
	strategy := NewMicrosoftStrategy(cfg)

	if strategy == nil {
		t.Fatal("NewMicrosoftStrategy returned nil")
	}

	if strategy.config != cfg {
		t.Error("Strategy config not set correctly")
	}

	if strategy.detector == nil {
		t.Error("Detector not initialized")
	}

	if strategy.httpClient == nil {
		t.Error("HTTP client not initialized")
	}

	if strategy.cache == nil {
		t.Error("Cache not initialized")
	}
}

// TestGetInfo tests the GetInfo method.
func TestGetInfo(t *testing.T) {
	cfg := createTestConfig()
	strategy := NewMicrosoftStrategy(cfg)
	
	info := strategy.GetInfo()
	
	if info.Name != "microsoft" {
		t.Errorf("Expected strategy name 'microsoft', got '%s'", info.Name)
	}
	
	if info.Priority != 200 {
		t.Errorf("Expected priority 200, got %d", info.Priority)
	}
	
	if len(info.SupportedTools) != 4 {
		t.Errorf("Expected 4 supported tools, got %d", len(info.SupportedTools))
	}
	
	expectedTools := map[string]bool{
		"msbuild": true, "dotnet": true, "netframework": true, "net": true,
	}
	
	for _, tool := range info.SupportedTools {
		if !expectedTools[tool] {
			t.Errorf("Unexpected supported tool: %s", tool)
		}
	}
}

// TestDetectFileType tests file type detection.
func TestDetectFileType(t *testing.T) {
	cfg := createTestConfig()
	strategy := NewMicrosoftStrategy(cfg)
	
	tests := []struct {
		name        string
		data        []byte
		url         string
		contentType string
		expected    string
	}{
		{
			name:     "ZIP magic bytes",
			data:     []byte("PK\x03\x04content"),
			url:      "http://example.com/file.bin",
			expected: "zip",
		},
		{
			name:     "EXE magic bytes",
			data:     []byte("MZcontent"),
			url:      "http://example.com/file.bin",
			expected: "exe",
		},
		{
			name:        "ZIP content type",
			data:        []byte("content"),
			url:         "http://example.com/file.bin",
			contentType: "application/zip",
			expected:    "zip",
		},
		{
			name:     "ZIP URL extension",
			data:     []byte("content"),
			url:      "http://example.com/file.zip",
			expected: "zip",
		},
		{
			name:     "EXE URL extension",
			data:     []byte("content"),
			url:      "http://example.com/file.exe",
			expected: "exe",
		},
		{
			name:     "NUPKG URL extension",
			data:     []byte("content"),
			url:      "http://example.com/package.nupkg",
			expected: "nupkg",
		},
		{
			name:     "Unknown type",
			data:     []byte("content"),
			url:      "http://example.com/file.bin",
			expected: "unknown",
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := strategy.detectFileType(tt.data, tt.url, tt.contentType)
			if result != tt.expected {
				t.Errorf("Expected file type '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

// TestGetFilename tests filename generation.
func TestGetFilename(t *testing.T) {
	cfg := createTestConfig()
	strategy := NewMicrosoftStrategy(cfg)
	
	tests := []struct {
		name     string
		url      string
		fileType string
		tool     string
		version  string
		expected string
	}{
		{
			name:     "URL with filename",
			url:      "http://example.com/path/dotnet-8.0.0.zip",
			fileType: "zip",
			tool:     "dotnet",
			version:  "8.0.0",
			expected: "dotnet-8.0.0.zip",
		},
		{
			name:     "URL with query params",
			url:      "http://example.com/download.zip?version=1.0",
			fileType: "zip",
			tool:     "dotnet",
			version:  "1.0.0",
			expected: "download.zip",
		},
		{
			name:     "Generated ZIP filename",
			url:      "http://example.com/path/",
			fileType: "zip",
			tool:     "dotnet",
			version:  "8.0.0",
			expected: "dotnet-8.0.0.zip",
		},
		{
			name:     "Generated EXE filename",
			url:      "http://example.com/path/",
			fileType: "exe",
			tool:     "msbuild",
			version:  "17.0.0",
			expected: "msbuild-17.0.0.exe",
		},
		{
			name:     "Generated NUPKG filename",
			url:      "http://example.com/path/",
			fileType: "nupkg",
			tool:     "dotnet",
			version:  "6.0.0",
			expected: "dotnet.6.0.0.nupkg",
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := strategy.getFilename(tt.url, tt.fileType, tt.tool, tt.version)
			if result != tt.expected {
				t.Errorf("Expected filename '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

// TestIsValidContentType tests content type validation.
func TestIsValidContentType(t *testing.T) {
	cfg := createTestConfig()
	strategy := NewMicrosoftStrategy(cfg)
	
	validTypes := []string{
		"application/zip",
		"application/x-zip-compressed",
		"application/octet-stream",
		"application/x-msdownload",
		"binary/octet-stream",
	}
	
	for _, contentType := range validTypes {
		if !strategy.isValidContentType(contentType) {
			t.Errorf("Content type '%s' should be valid", contentType)
		}
	}
	
	invalidTypes := []string{
		"text/html",
		"application/json",
		"image/jpeg",
	}
	
	for _, contentType := range invalidTypes {
		if strategy.isValidContentType(contentType) {
			t.Errorf("Content type '%s' should be invalid", contentType)
		}
	}
}

// TestCalculateDataChecksum tests checksum calculation.
func TestCalculateDataChecksum(t *testing.T) {
	cfg := createTestConfig()
	strategy := NewMicrosoftStrategy(cfg)
	
	data := []byte("test data for checksum")
	checksum1 := strategy.calculateDataChecksum(data)
	checksum2 := strategy.calculateDataChecksum(data)
	
	if checksum1 != checksum2 {
		t.Error("Checksums should be identical for same data")
	}
	
	if len(checksum1) != 64 { // SHA256 hex string length
		t.Errorf("Expected checksum length 64, got %d", len(checksum1))
	}
	
	// Test with different data
	differentData := []byte("different test data")
	differentChecksum := strategy.calculateDataChecksum(differentData)
	
	if checksum1 == differentChecksum {
		t.Error("Different data should produce different checksums")
	}
}

// TestCacheOperations tests cache operations.
func TestCacheOperations(t *testing.T) {
	cfg := createTestConfig()
	strategy := NewMicrosoftStrategy(cfg)
	
	// Test cache miss
	cacheKey := "dotnet-8.0.0"
	cached := strategy.getCachedDownload(cacheKey)
	if cached != nil {
		t.Error("Expected cache miss for new key")
	}
	
	// Create mock response
	response := &DownloadResponse{
		Data:        []byte("test data"),
		ContentType: "application/zip",
		Filename:    "dotnet-8.0.0.zip",
		Size:        9,
		Metadata:    map[string]string{"source": "microsoft"},
	}
	
	// Test caching
	err := strategy.cacheDownload(cacheKey, "http://example.com/test.zip", response)
	if err != nil {
		t.Errorf("Failed to cache download: %v", err)
	}
	
	// Test cache hit
	cached = strategy.getCachedDownload(cacheKey)
	if cached == nil {
		t.Error("Expected cache hit after caching")
	}
	
	if cached.Size != response.Size {
		t.Errorf("Cached size mismatch: expected %d, got %d", response.Size, cached.Size)
	}
	
	if cached.ContentType != response.ContentType {
		t.Errorf("Cached content type mismatch: expected %s, got %s", response.ContentType, cached.ContentType)
	}
	
	// Test cache validity
	if !strategy.isCacheValid(cached) {
		t.Error("Fresh cache entry should be valid")
	}
	
	// Test cache removal
	strategy.removeCacheEntry(cacheKey)
	cached = strategy.getCachedDownload(cacheKey)
	if cached != nil {
		t.Error("Cache entry should be removed")
	}
}

// TestReadResponseBody tests response body reading.
func TestReadResponseBody(t *testing.T) {
	cfg := createTestConfig()
	strategy := NewMicrosoftStrategy(cfg)
	
	// Test small file
	smallData := []byte("small test data")
	data, err := strategy.readResponseBody(bytes.NewReader(smallData), int64(len(smallData)))
	if err != nil {
		t.Errorf("Failed to read small response body: %v", err)
	}
	
	if !bytes.Equal(data, smallData) {
		t.Error("Read data doesn't match original")
	}
	
	// Test large file simulation (> 10MB threshold)
	largeSize := int64(15 * 1024 * 1024) // 15MB
	largeData := make([]byte, 1024) // Use smaller data but report larger size
	data, err = strategy.readResponseBody(bytes.NewReader(largeData), largeSize)
	if err != nil {
		t.Errorf("Failed to read large response body: %v", err)
	}
	
	if !bytes.Equal(data, largeData) {
		t.Error("Read large data doesn't match original")
	}
}

// Helper function to create test configuration.
func createTestConfig() *config.Config {
	return &config.Config{
		Microsoft: struct {
			UserAgent    string            `yaml:"user_agent"`
			Headers      map[string]string `yaml:"headers"`
			APITimeout   int               `yaml:"api_timeout"`
			MaxFileSize  int64             `yaml:"max_file_size"`
		}{
			UserAgent:   "MSBuild-Manager-Test/1.0.0",
			Headers:     make(map[string]string),
			APITimeout:  30,
			MaxFileSize: 2 * 1024 * 1024 * 1024, // 2GB
		},
	}
}

// TestProgressReader tests the progress reader functionality.
func TestProgressReader(t *testing.T) {
	data := []byte("test data for progress reading")
	totalSize := int64(len(data))
	var reportedProgress []int64
	
	callback := func(downloaded, total int64) {
		reportedProgress = append(reportedProgress, downloaded)
		if total != totalSize {
			t.Errorf("Expected total %d, got %d", totalSize, total)
		}
	}
	
	reader := &progressReader{
		reader:   bytes.NewReader(data),
		callback: callback,
		total:    totalSize,
	}
	
	// Read in small chunks to test progress reporting
	buffer := make([]byte, 10)
	var allData []byte
	
	for {
		n, err := reader.Read(buffer)
		if n > 0 {
			allData = append(allData, buffer[:n]...)
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			t.Errorf("Unexpected error: %v", err)
		}
	}
	
	// Verify data integrity
	if !bytes.Equal(allData, data) {
		t.Error("Progress reader altered the data")
	}
	
	// Verify progress reporting
	if len(reportedProgress) == 0 {
		t.Error("No progress was reported")
	}
	
	// Final reported progress should equal total size
	finalProgress := reportedProgress[len(reportedProgress)-1]
	if finalProgress != totalSize {
		t.Errorf("Final progress %d doesn't match total size %d", finalProgress, totalSize)
	}
}

