// Package security/manager provides centralized security management
// for coordinating all security components and policies.
package security

import (
	"context"
	"fmt"
	"sync"

	"msbuild-manager/internal/config"
)

// SecurityManager coordinates all security components and policies.
type SecurityManager struct {
	config             *SecurityConfig
	auditLogger        *AuditLogger
	credentialStore    *CredentialStore
	urlValidator       *URLValidator
	pathValidator      *PathValidator
	contentValidator   *ContentTypeValidator
	headerValidator    *HeaderValidator
	checksumVerifier   *ChecksumVerifier
	integrityValidator *IntegrityValidator
	rateLimiter        *RateLimiter
	concurrencyLimiter *ConcurrencyLimiter
	bandwidthLimiter   *BandwidthLimiter
	certValidator      *CertificateValidator
	extractSanitizer   *ExtractSanitizer
	configValidator    *SecureConfigValidator
	mutex              sync.RWMutex
}

// SecurityManagerConfig holds configuration for the security manager.
type SecurityManagerConfig struct {
	EnableAuditLogging       bool   `yaml:"enable_audit_logging"`
	EnableRateLimiting       bool   `yaml:"enable_rate_limiting"`
	EnableCertificatePinning bool   `yaml:"enable_certificate_pinning"`
	EnableIntegrityChecking  bool   `yaml:"enable_integrity_checking"`
	MasterPassword          string `yaml:"master_password,omitempty"`
	AuditLogPath            string `yaml:"audit_log_path"`
	SecurityLevel           string `yaml:"security_level"` // "strict", "normal", "permissive"
}

// DefaultSecurityManagerConfig returns default security manager configuration.
func DefaultSecurityManagerConfig() *SecurityManagerConfig {
	return &SecurityManagerConfig{
		EnableAuditLogging:       true,
		EnableRateLimiting:       true,
		EnableCertificatePinning: true,
		EnableIntegrityChecking:  true,
		AuditLogPath:            "logs/security-audit.json",
		SecurityLevel:           "strict",
	}
}

// NewSecurityManager creates a new security manager.
func NewSecurityManager(cfg *config.Config, securityConfig *SecurityManagerConfig) (*SecurityManager, error) {
	if securityConfig == nil {
		securityConfig = DefaultSecurityManagerConfig()
	}

	// Initialize audit logger
	var auditLogger *AuditLogger
	if securityConfig.EnableAuditLogging {
		auditConfig := DefaultAuditConfig()
		auditConfig.LogFilePath = securityConfig.AuditLogPath
		
		var err error
		auditLogger, err = NewAuditLogger(auditConfig)
		if err != nil {
			return nil, fmt.Errorf("failed to initialize audit logger: %w", err)
		}
	}

	// Initialize credential store if master password is provided
	var credentialStore *CredentialStore
	if securityConfig.MasterPassword != "" {
		var err error
		credentialStore, err = NewCredentialStore(securityConfig.MasterPassword, auditLogger)
		if err != nil {
			return nil, fmt.Errorf("failed to initialize credential store: %w", err)
		}
	}

	// Initialize validators
	urlValidator := NewURLValidator()
	pathValidator := NewPathValidator()
	contentValidator := NewContentTypeValidator()
	headerValidator := NewHeaderValidator()
	checksumVerifier := NewChecksumVerifier(SHA256)
	integrityValidator := NewIntegrityValidator(securityConfig.EnableIntegrityChecking)
	certValidator := NewCertificateValidator()
	extractSanitizer := NewExtractSanitizer()
	configValidator := NewSecureConfigValidator(auditLogger)

	// Initialize rate limiters
	var rateLimiter *RateLimiter
	var concurrencyLimiter *ConcurrencyLimiter
	var bandwidthLimiter *BandwidthLimiter

	if securityConfig.EnableRateLimiting {
		rateLimitConfig := DefaultRateLimitConfig()
		rateLimiter = NewRateLimiter(rateLimitConfig, auditLogger)
		concurrencyLimiter = NewConcurrencyLimiter(rateLimitConfig.MaxConcurrentDownloads, auditLogger)
		
		bandwidthConfig := DefaultBandwidthLimitConfig()
		bandwidthLimiter = NewBandwidthLimiter(bandwidthConfig, auditLogger)
	}

	// Add allowed hosts for Nexus if configured
	if cfg != nil && cfg.Nexus.Host != "" {
		urlValidator.AddAllowedHost(cfg.Nexus.Host)
	}

	return &SecurityManager{
		config:             DefaultSecurityConfig(),
		auditLogger:        auditLogger,
		credentialStore:    credentialStore,
		urlValidator:       urlValidator,
		pathValidator:      pathValidator,
		contentValidator:   contentValidator,
		headerValidator:    headerValidator,
		checksumVerifier:   checksumVerifier,
		integrityValidator: integrityValidator,
		rateLimiter:        rateLimiter,
		concurrencyLimiter: concurrencyLimiter,
		bandwidthLimiter:   bandwidthLimiter,
		certValidator:      certValidator,
		extractSanitizer:   extractSanitizer,
		configValidator:    configValidator,
	}, nil
}

// ValidateDownloadRequest performs comprehensive validation of a download request.
func (sm *SecurityManager) ValidateDownloadRequest(ctx context.Context, tool, version string, headers map[string]string) error {
	sm.mutex.RLock()
	defer sm.mutex.RUnlock()

	clientIP := GetClientIP(ctx)

	// Rate limiting
	if sm.rateLimiter != nil {
		if err := sm.rateLimiter.CheckRateLimit(ctx, clientIP, "download"); err != nil {
			return fmt.Errorf("rate limit validation failed: %w", err)
		}
	}

	// Concurrency limiting
	if sm.concurrencyLimiter != nil {
		if err := sm.concurrencyLimiter.AcquireSlot(ctx, clientIP, "download"); err != nil {
			return fmt.Errorf("concurrency limit validation failed: %w", err)
		}
		// Note: Release slot should be called by the caller after download completes
	}

	// Input validation
	if tool == "" || version == "" {
		return fmt.Errorf("tool and version are required")
	}

	// Header validation
	if sm.headerValidator != nil && headers != nil {
		if err := sm.headerValidator.ValidateHeaders(headers); err != nil {
			return fmt.Errorf("header validation failed: %w", err)
		}
	}

	return nil
}

// ValidateURL validates a URL for security.
func (sm *SecurityManager) ValidateURL(ctx context.Context, rawURL string) error {
	if sm.urlValidator == nil {
		return nil
	}

	_, err := sm.urlValidator.ValidateURL(rawURL)
	if err != nil {
		if sm.auditLogger != nil {
			sm.auditLogger.LogSecurityViolation(ctx, "url_validation", "invalid_url", rawURL,
				fmt.Sprintf("URL validation failed: %v", err),
				map[string]interface{}{
					"url": rawURL,
				})
		}
		return fmt.Errorf("URL validation failed: %w", err)
	}

	return nil
}

// ValidatePath validates a file path for security.
func (sm *SecurityManager) ValidatePath(ctx context.Context, path string) (string, error) {
	if sm.pathValidator == nil {
		return path, nil
	}

	safePath, err := sm.pathValidator.ValidatePath(path)
	if err != nil {
		if sm.auditLogger != nil {
			sm.auditLogger.LogSecurityViolation(ctx, "path_validation", "invalid_path", path,
				fmt.Sprintf("Path validation failed: %v", err),
				map[string]interface{}{
					"path": path,
				})
		}
		return "", fmt.Errorf("path validation failed: %w", err)
	}

	return safePath, nil
}

// ValidateContentType validates a content type for security.
func (sm *SecurityManager) ValidateContentType(ctx context.Context, contentType string) error {
	if sm.contentValidator == nil {
		return nil
	}

	err := sm.contentValidator.ValidateContentType(contentType)
	if err != nil {
		if sm.auditLogger != nil {
			sm.auditLogger.LogSecurityViolation(ctx, "content_validation", "invalid_content_type", contentType,
				fmt.Sprintf("Content type validation failed: %v", err),
				map[string]interface{}{
					"content_type": contentType,
				})
		}
		return fmt.Errorf("content type validation failed: %w", err)
	}

	return nil
}

// VerifyChecksum verifies data integrity using checksums.
func (sm *SecurityManager) VerifyChecksum(ctx context.Context, data []byte, expectedChecksum string) error {
	if sm.checksumVerifier == nil {
		return nil
	}

	err := sm.checksumVerifier.VerifyChecksum(data, expectedChecksum)
	if err != nil {
		if sm.auditLogger != nil {
			sm.auditLogger.LogSecurityViolation(ctx, "integrity", "checksum_failed", "data",
				fmt.Sprintf("Checksum verification failed: %v", err),
				map[string]interface{}{
					"expected_checksum": expectedChecksum,
					"data_size":        len(data),
				})
		}
		return fmt.Errorf("checksum verification failed: %w", err)
	}

	return nil
}

// ValidateDownloadIntegrity performs comprehensive integrity validation.
func (sm *SecurityManager) ValidateDownloadIntegrity(ctx context.Context, filePath string, metadata DownloadMetadata) error {
	if sm.integrityValidator == nil {
		return nil
	}

	err := sm.integrityValidator.ValidateDownload(filePath, metadata)
	if err != nil {
		if sm.auditLogger != nil {
			sm.auditLogger.LogSecurityViolation(ctx, "integrity", "validation_failed", filePath,
				fmt.Sprintf("Download integrity validation failed: %v", err),
				map[string]interface{}{
					"file_path":        filePath,
					"expected_size":    metadata.ExpectedSize,
					"expected_checksum": metadata.ExpectedChecksum,
					"source":          metadata.Source,
				})
		}
		return fmt.Errorf("download integrity validation failed: %w", err)
	}

	return nil
}

// LogDownloadActivity logs download-related security events.
func (sm *SecurityManager) LogDownloadActivity(ctx context.Context, activity, tool, version string, success bool, details map[string]interface{}) {
	if sm.auditLogger == nil {
		return
	}

	if success {
		sm.auditLogger.LogDownloadSuccess(ctx, activity, 0, 0, "")
	} else {
		sm.auditLogger.LogSecurityViolation(ctx, "download", activity, fmt.Sprintf("%s-%s", tool, version),
			fmt.Sprintf("Download activity: %s", activity), details)
	}
}

// GetCredentials retrieves credentials securely.
func (sm *SecurityManager) GetCredentials(ctx context.Context, serviceName, username string) (*Credential, error) {
	if sm.credentialStore == nil {
		return nil, fmt.Errorf("credential store not initialized")
	}

	return sm.credentialStore.RetrieveCredential(ctx, serviceName, username)
}

// StoreCredentials stores credentials securely.
func (sm *SecurityManager) StoreCredentials(ctx context.Context, serviceName, username, password string) (string, error) {
	if sm.credentialStore == nil {
		return "", fmt.Errorf("credential store not initialized")
	}

	return sm.credentialStore.StoreCredential(ctx, serviceName, username, password)
}

// ValidateConfig validates configuration for security issues.
func (sm *SecurityManager) ValidateConfig(ctx context.Context, configPath string, config map[string]interface{}) error {
	if sm.configValidator == nil {
		return nil
	}

	return sm.configValidator.ValidateConfigSecurity(ctx, configPath, config)
}

// CheckBandwidthLimit checks bandwidth usage limits.
func (sm *SecurityManager) CheckBandwidthLimit(ctx context.Context, clientIP string, downloadSize int64) error {
	if sm.bandwidthLimiter == nil {
		return nil
	}

	return sm.bandwidthLimiter.CheckBandwidthLimit(ctx, clientIP, downloadSize)
}

// RecordBandwidthUsage records actual bandwidth usage.
func (sm *SecurityManager) RecordBandwidthUsage(clientIP string, bytesUsed int64) {
	if sm.bandwidthLimiter != nil {
		sm.bandwidthLimiter.RecordBandwidthUsage(clientIP, bytesUsed)
	}
}

// ReleaseConcurrencySlot releases a concurrency slot.
func (sm *SecurityManager) ReleaseConcurrencySlot(clientIP, operation string) {
	if sm.concurrencyLimiter != nil {
		sm.concurrencyLimiter.ReleaseSlot(clientIP, operation)
	}
}

// GetSecurityStats returns security statistics and status.
func (sm *SecurityManager) GetSecurityStats(ctx context.Context) (*SecurityStats, error) {
	sm.mutex.RLock()
	defer sm.mutex.RUnlock()

	stats := &SecurityStats{
		EnabledFeatures: make(map[string]bool),
		ComponentStats:  make(map[string]interface{}),
	}

	// Check enabled features
	stats.EnabledFeatures["audit_logging"] = sm.auditLogger != nil
	stats.EnabledFeatures["rate_limiting"] = sm.rateLimiter != nil
	stats.EnabledFeatures["credential_store"] = sm.credentialStore != nil
	stats.EnabledFeatures["integrity_validation"] = sm.integrityValidator != nil
	stats.EnabledFeatures["bandwidth_limiting"] = sm.bandwidthLimiter != nil

	// Get component statistics
	if sm.auditLogger != nil {
		if auditStats, err := sm.auditLogger.GetStats(); err == nil {
			stats.ComponentStats["audit"] = auditStats
		}
	}

	if sm.concurrencyLimiter != nil {
		stats.ComponentStats["concurrency"] = sm.concurrencyLimiter.GetStats()
	}

	return stats, nil
}

// Close cleanly shuts down the security manager.
func (sm *SecurityManager) Close() error {
	sm.mutex.Lock()
	defer sm.mutex.Unlock()

	var errors []error

	// Close audit logger
	if sm.auditLogger != nil {
		if err := sm.auditLogger.Close(); err != nil {
			errors = append(errors, fmt.Errorf("failed to close audit logger: %w", err))
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("errors during security manager shutdown: %v", errors)
	}

	return nil
}

// SecurityStats holds security statistics and status information.
type SecurityStats struct {
	EnabledFeatures map[string]bool                `json:"enabled_features"`
	ComponentStats  map[string]interface{}         `json:"component_stats"`
}

// GetURLValidator returns the URL validator (for external use).
func (sm *SecurityManager) GetURLValidator() *URLValidator {
	return sm.urlValidator
}

// GetPathValidator returns the path validator (for external use).
func (sm *SecurityManager) GetPathValidator() *PathValidator {
	return sm.pathValidator
}

// GetExtractSanitizer returns the extract sanitizer (for external use).
func (sm *SecurityManager) GetExtractSanitizer() *ExtractSanitizer {
	return sm.extractSanitizer
}

// GetAuditLogger returns the audit logger (for external use).
func (sm *SecurityManager) GetAuditLogger() *AuditLogger {
	return sm.auditLogger
}

// GetRateLimiter returns the rate limiter (for external use).
func (sm *SecurityManager) GetRateLimiter() *RateLimiter {
	return sm.rateLimiter
}

// GetConcurrencyLimiter returns the concurrency limiter (for external use).
func (sm *SecurityManager) GetConcurrencyLimiter() *ConcurrencyLimiter {
	return sm.concurrencyLimiter
}

// GetBandwidthLimiter returns the bandwidth limiter (for external use).
func (sm *SecurityManager) GetBandwidthLimiter() *BandwidthLimiter {
	return sm.bandwidthLimiter
}