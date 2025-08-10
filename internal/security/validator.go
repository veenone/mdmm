// Package security provides comprehensive security utilities for safe download operations
// including input validation, URL security, path sanitization, and cryptographic verification.
package security

import (
	"crypto/x509"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
)

// URLValidator provides secure URL validation and sanitization.
type URLValidator struct {
	allowedHosts    map[string]bool
	allowedSchemes  map[string]bool
	maxURLLength    int
	maxPathLength   int
}

// NewURLValidator creates a new URL validator with secure defaults.
func NewURLValidator() *URLValidator {
	return &URLValidator{
		allowedHosts: map[string]bool{
			"download.microsoft.com":        true,
			"aka.ms":                       true,
			"dotnetcli.azureedge.net":      true,
			"dotnetbuilds.azureedge.net":   true,
			"go.microsoft.com":             true,
			"www.microsoft.com":            true,
			"dotnet.microsoft.com":         true,
		},
		allowedSchemes: map[string]bool{
			"https": true,
		},
		maxURLLength:  2048,
		maxPathLength: 512,
	}
}

// ValidateURL validates and sanitizes a URL for security.
func (v *URLValidator) ValidateURL(rawURL string) (*url.URL, error) {
	// Check URL length
	if len(rawURL) > v.maxURLLength {
		return nil, fmt.Errorf("URL exceeds maximum length of %d characters", v.maxURLLength)
	}

	// Parse URL
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL format: %w", err)
	}

	// Validate scheme
	if !v.allowedSchemes[parsedURL.Scheme] {
		return nil, fmt.Errorf("invalid URL scheme '%s', only HTTPS allowed", parsedURL.Scheme)
	}

	// Validate host
	if !v.isHostAllowed(parsedURL.Host) {
		return nil, fmt.Errorf("host '%s' not in allowed list", parsedURL.Host)
	}

	// Validate path length
	if len(parsedURL.Path) > v.maxPathLength {
		return nil, fmt.Errorf("URL path exceeds maximum length of %d characters", v.maxPathLength)
	}

	// Check for suspicious patterns
	if err := v.checkSuspiciousPatterns(parsedURL); err != nil {
		return nil, fmt.Errorf("suspicious URL pattern detected: %w", err)
	}

	return parsedURL, nil
}

// AddAllowedHost adds a host to the allowed list (for Nexus servers).
func (v *URLValidator) AddAllowedHost(host string) {
	v.allowedHosts[host] = true
}

// isHostAllowed checks if a host is in the allowed list.
func (v *URLValidator) isHostAllowed(host string) bool {
	return v.allowedHosts[host]
}

// checkSuspiciousPatterns checks for suspicious URL patterns.
func (v *URLValidator) checkSuspiciousPatterns(u *url.URL) error {
	// Check for path traversal attempts
	if strings.Contains(u.Path, "..") {
		return fmt.Errorf("path traversal detected in URL path")
	}

	// Check for encoded suspicious characters
	suspicious := []string{"%2e%2e", "%2f%2e%2e", "%5c", "%00"}
	fullURL := u.String()
	for _, pattern := range suspicious {
		if strings.Contains(strings.ToLower(fullURL), pattern) {
			return fmt.Errorf("encoded suspicious characters detected")
		}
	}

	// Check for double encoding
	if strings.Contains(fullURL, "%25") {
		return fmt.Errorf("potential double URL encoding detected")
	}

	return nil
}

// PathValidator provides secure path validation and sanitization.
type PathValidator struct {
	maxPathLength    int
	maxFilenameLength int
	allowedExtensions map[string]bool
}

// NewPathValidator creates a new path validator with secure defaults.
func NewPathValidator() *PathValidator {
	return &PathValidator{
		maxPathLength:    512,
		maxFilenameLength: 255,
		allowedExtensions: map[string]bool{
			".zip":   true,
			".exe":   true,
			".msi":   true,
			".nupkg": true,
			".deb":   true,
			".rpm":   true,
			".tar.gz": true,
		},
	}
}

// ValidatePath validates and sanitizes a file path.
func (v *PathValidator) ValidatePath(path string) (string, error) {
	// Check path length
	if len(path) > v.maxPathLength {
		return "", fmt.Errorf("path exceeds maximum length of %d characters", v.maxPathLength)
	}

	// Clean the path
	cleanPath := filepath.Clean(path)

	// Check for path traversal
	if strings.Contains(cleanPath, "..") {
		return "", fmt.Errorf("path traversal detected in path: %s", path)
	}

	// Check if path is absolute (should not be for security)
	if filepath.IsAbs(cleanPath) && !strings.HasPrefix(cleanPath, "tools/") {
		return "", fmt.Errorf("absolute paths not allowed outside tools directory: %s", path)
	}

	return cleanPath, nil
}

// SanitizeFilename sanitizes a filename for safe storage.
func (v *PathValidator) SanitizeFilename(filename string) (string, error) {
	// Check filename length
	if len(filename) > v.maxFilenameLength {
		return "", fmt.Errorf("filename exceeds maximum length of %d characters", v.maxFilenameLength)
	}

	// Remove dangerous characters
	reg := regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
	sanitized := reg.ReplaceAllString(filename, "_")

	// Validate file extension
	ext := strings.ToLower(filepath.Ext(sanitized))
	if ext != "" && !v.allowedExtensions[ext] {
		return "", fmt.Errorf("file extension '%s' not allowed", ext)
	}

	// Ensure filename is not empty after sanitization
	if sanitized == "" || sanitized == "." || sanitized == ".." {
		return "", fmt.Errorf("invalid filename after sanitization")
	}

	return sanitized, nil
}

// ExtractSanitizer provides secure archive extraction utilities.
type ExtractSanitizer struct {
	maxFiles      int
	maxFileSize   int64
	maxTotalSize  int64
	pathValidator *PathValidator
}

// NewExtractSanitizer creates a new extraction sanitizer.
func NewExtractSanitizer() *ExtractSanitizer {
	return &ExtractSanitizer{
		maxFiles:      10000,                    // Maximum files in archive
		maxFileSize:   500 * 1024 * 1024,       // 500MB per file
		maxTotalSize:  2 * 1024 * 1024 * 1024,  // 2GB total
		pathValidator: NewPathValidator(),
	}
}

// ValidateExtractionPath validates a path from an archive for safe extraction.
func (es *ExtractSanitizer) ValidateExtractionPath(archivePath, destDir string) (string, error) {
	// Clean the archive path
	cleanPath := filepath.Clean(archivePath)

	// Check for path traversal
	if strings.Contains(cleanPath, "..") || filepath.IsAbs(cleanPath) {
		return "", fmt.Errorf("unsafe archive path detected: %s", archivePath)
	}

	// Construct full destination path
	fullPath := filepath.Join(destDir, cleanPath)

	// Ensure the resulting path is within the destination directory
	absDestDir, err := filepath.Abs(destDir)
	if err != nil {
		return "", fmt.Errorf("failed to resolve destination directory: %w", err)
	}

	absFullPath, err := filepath.Abs(fullPath)
	if err != nil {
		return "", fmt.Errorf("failed to resolve extraction path: %w", err)
	}

	// Check if the resolved path is within the destination directory
	relPath, err := filepath.Rel(absDestDir, absFullPath)
	if err != nil || strings.HasPrefix(relPath, "..") {
		return "", fmt.Errorf("extraction path outside destination directory: %s", archivePath)
	}

	return fullPath, nil
}

// ContentTypeValidator validates HTTP content types.
type ContentTypeValidator struct {
	allowedTypes map[string]bool
}

// NewContentTypeValidator creates a new content type validator.
func NewContentTypeValidator() *ContentTypeValidator {
	return &ContentTypeValidator{
		allowedTypes: map[string]bool{
			"application/zip":              true,
			"application/x-zip-compressed": true,
			"application/octet-stream":     true,
			"application/x-msdownload":     true,
			"application/x-msdos-program":  true,
			"application/x-msi":            true,
			"binary/octet-stream":          true,
		},
	}
}

// ValidateContentType validates if a content type is safe for download.
func (ctv *ContentTypeValidator) ValidateContentType(contentType string) error {
	if contentType == "" {
		return nil // Allow empty content type (will be validated by other means)
	}

	// Normalize content type (remove charset, etc.)
	normalized := strings.Split(strings.ToLower(contentType), ";")[0]
	normalized = strings.TrimSpace(normalized)

	if !ctv.allowedTypes[normalized] {
		return fmt.Errorf("content type '%s' not allowed for download", contentType)
	}

	return nil
}

// HeaderValidator validates HTTP headers for security.
type HeaderValidator struct {
	maxHeaderCount int
	maxHeaderValue int
}

// NewHeaderValidator creates a new header validator.
func NewHeaderValidator() *HeaderValidator {
	return &HeaderValidator{
		maxHeaderCount: 50,
		maxHeaderValue: 8192,
	}
}

// ValidateHeaders validates HTTP headers for security issues.
func (hv *HeaderValidator) ValidateHeaders(headers map[string]string) error {
	if len(headers) > hv.maxHeaderCount {
		return fmt.Errorf("too many headers: %d exceeds limit of %d", len(headers), hv.maxHeaderCount)
	}

	for key, value := range headers {
		if len(value) > hv.maxHeaderValue {
			return fmt.Errorf("header '%s' value exceeds maximum length", key)
		}

		// Check for header injection attempts
		if strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("header injection attempt detected in '%s'", key)
		}

		// Validate specific security-sensitive headers
		if strings.ToLower(key) == "host" {
			if _, err := url.Parse("https://" + value); err != nil {
				return fmt.Errorf("invalid host header value: %s", value)
			}
		}
	}

	return nil
}

// CertificateValidator provides certificate validation utilities.
type CertificateValidator struct {
	pinnedCerts map[string][][]byte // hostname -> list of allowed cert fingerprints
}

// NewCertificateValidator creates a new certificate validator.
func NewCertificateValidator() *CertificateValidator {
	validator := &CertificateValidator{
		pinnedCerts: make(map[string][][]byte),
	}

	// Pin Microsoft certificates (these should be updated periodically)
	// Note: In production, these should be loaded from a secure configuration
	validator.addMicrosoftPins()

	return validator
}

// addMicrosoftPins adds certificate pins for Microsoft domains.
func (cv *CertificateValidator) addMicrosoftPins() {
	// This is a simplified example - in production, you would use actual certificate fingerprints
	// These fingerprints should be obtained from Microsoft's certificate transparency logs
	// and updated regularly through a secure process
}

// ValidateCertificate validates a certificate against pinned certificates.
func (cv *CertificateValidator) ValidateCertificate(hostname string, certs []*x509.Certificate) error {
	pins, hasPins := cv.pinnedCerts[hostname]
	if !hasPins {
		// No pins for this host, rely on system validation
		return nil
	}

	// Check if any certificate matches the pinned certificates
	for _, cert := range certs {
		certFingerprint := cert.Raw
		for _, pin := range pins {
			if string(certFingerprint) == string(pin) {
				return nil // Valid pinned certificate found
			}
		}
	}

	return fmt.Errorf("certificate pin validation failed for %s", hostname)
}

// SecurityConfig holds security configuration parameters.
type SecurityConfig struct {
	EnableURLValidation       bool
	EnablePathValidation      bool
	EnableContentValidation   bool
	EnableCertificatePinning  bool
	MaxDownloadSize          int64
	MaxCacheSize             int64
	MaxCacheAge              int // hours
}

// DefaultSecurityConfig returns a default security configuration.
func DefaultSecurityConfig() *SecurityConfig {
	return &SecurityConfig{
		EnableURLValidation:      true,
		EnablePathValidation:     true,
		EnableContentValidation:  true,
		EnableCertificatePinning: true,
		MaxDownloadSize:         2 * 1024 * 1024 * 1024, // 2GB
		MaxCacheSize:            10 * 1024 * 1024 * 1024, // 10GB
		MaxCacheAge:             24, // 24 hours
	}
}