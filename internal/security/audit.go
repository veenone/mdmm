// Package security/audit provides comprehensive security auditing and logging
// for download operations and security events.
package security

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// AuditLevel represents the severity level of audit events.
type AuditLevel string

const (
	AuditLevelInfo     AuditLevel = "INFO"
	AuditLevelWarning  AuditLevel = "WARNING"
	AuditLevelError    AuditLevel = "ERROR"
	AuditLevelCritical AuditLevel = "CRITICAL"
)

// AuditEvent represents a security audit event.
type AuditEvent struct {
	ID          string                 `json:"id"`
	Timestamp   time.Time             `json:"timestamp"`
	Level       AuditLevel            `json:"level"`
	Category    string                `json:"category"`
	Action      string                `json:"action"`
	Resource    string                `json:"resource"`
	User        string                `json:"user,omitempty"`
	RemoteIP    string                `json:"remote_ip,omitempty"`
	UserAgent   string                `json:"user_agent,omitempty"`
	Success     bool                  `json:"success"`
	Message     string                `json:"message"`
	Details     map[string]interface{} `json:"details,omitempty"`
	Duration    time.Duration         `json:"duration,omitempty"`
}

// AuditLogger provides secure audit logging capabilities.
type AuditLogger struct {
	config    *AuditConfig
	logFile   *os.File
	mutex     sync.RWMutex
	buffer    []*AuditEvent
	bufferMux sync.Mutex
}

// AuditConfig holds audit logging configuration.
type AuditConfig struct {
	Enabled          bool          `json:"enabled"`
	LogFilePath      string        `json:"log_file_path"`
	MaxFileSize      int64         `json:"max_file_size"`      // bytes
	MaxAge           time.Duration `json:"max_age"`            // retention period
	BufferSize       int           `json:"buffer_size"`        // events before flush
	FlushInterval    time.Duration `json:"flush_interval"`     // auto-flush interval
	EnableConsole    bool          `json:"enable_console"`     // also log to console
	MinLevel         AuditLevel    `json:"min_level"`          // minimum level to log
}

// DefaultAuditConfig returns a default audit configuration.
func DefaultAuditConfig() *AuditConfig {
	return &AuditConfig{
		Enabled:       true,
		LogFilePath:   "logs/security-audit.json",
		MaxFileSize:   100 * 1024 * 1024, // 100MB
		MaxAge:        30 * 24 * time.Hour, // 30 days
		BufferSize:    100,
		FlushInterval: 30 * time.Second,
		EnableConsole: false,
		MinLevel:      AuditLevelInfo,
	}
}

// NewAuditLogger creates a new audit logger.
func NewAuditLogger(config *AuditConfig) (*AuditLogger, error) {
	if config == nil {
		config = DefaultAuditConfig()
	}

	logger := &AuditLogger{
		config: config,
		buffer: make([]*AuditEvent, 0, config.BufferSize),
	}

	if config.Enabled {
		if err := logger.initializeLogFile(); err != nil {
			return nil, fmt.Errorf("failed to initialize audit log file: %w", err)
		}

		// Start background flush routine
		go logger.backgroundFlush()
	}

	return logger, nil
}

// initializeLogFile creates and opens the audit log file.
func (al *AuditLogger) initializeLogFile() error {
	// Ensure log directory exists
	logDir := filepath.Dir(al.config.LogFilePath)
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return fmt.Errorf("failed to create log directory: %w", err)
	}

	// Open log file with append mode
	file, err := os.OpenFile(al.config.LogFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("failed to open audit log file: %w", err)
	}

	al.logFile = file
	return nil
}

// LogDownloadAttempt logs a download attempt.
func (al *AuditLogger) LogDownloadAttempt(ctx context.Context, tool, version, source, url string) string {
	eventID := al.generateEventID()
	
	event := &AuditEvent{
		ID:        eventID,
		Timestamp: time.Now(),
		Level:     AuditLevelInfo,
		Category:  "download",
		Action:    "download_attempt",
		Resource:  fmt.Sprintf("%s-%s", tool, version),
		Success:   true,
		Message:   fmt.Sprintf("Attempting to download %s %s from %s", tool, version, source),
		Details: map[string]interface{}{
			"tool":    tool,
			"version": version,
			"source":  source,
			"url":     url,
		},
	}

	al.addContextInfo(ctx, event)
	al.logEvent(event)
	return eventID
}

// LogDownloadSuccess logs a successful download.
func (al *AuditLogger) LogDownloadSuccess(ctx context.Context, eventID string, duration time.Duration, size int64, checksum string) {
	event := &AuditEvent{
		ID:        eventID,
		Timestamp: time.Now(),
		Level:     AuditLevelInfo,
		Category:  "download",
		Action:    "download_success",
		Success:   true,
		Message:   "Download completed successfully",
		Duration:  duration,
		Details: map[string]interface{}{
			"size_bytes": size,
			"checksum":   checksum,
		},
	}

	al.addContextInfo(ctx, event)
	al.logEvent(event)
}

// LogDownloadFailure logs a failed download.
func (al *AuditLogger) LogDownloadFailure(ctx context.Context, eventID string, duration time.Duration, err error) {
	event := &AuditEvent{
		ID:        eventID,
		Timestamp: time.Now(),
		Level:     AuditLevelError,
		Category:  "download",
		Action:    "download_failure",
		Success:   false,
		Message:   fmt.Sprintf("Download failed: %v", err),
		Duration:  duration,
		Details: map[string]interface{}{
			"error": err.Error(),
		},
	}

	al.addContextInfo(ctx, event)
	al.logEvent(event)
}

// LogSecurityViolation logs a security violation.
func (al *AuditLogger) LogSecurityViolation(ctx context.Context, category, action, resource, message string, details map[string]interface{}) {
	event := &AuditEvent{
		ID:        al.generateEventID(),
		Timestamp: time.Now(),
		Level:     AuditLevelCritical,
		Category:  category,
		Action:    action,
		Resource:  resource,
		Success:   false,
		Message:   message,
		Details:   details,
	}

	al.addContextInfo(ctx, event)
	al.logEvent(event)
}

// LogCacheOperation logs cache-related operations.
func (al *AuditLogger) LogCacheOperation(ctx context.Context, action, key string, success bool, details map[string]interface{}) {
	level := AuditLevelInfo
	if !success {
		level = AuditLevelWarning
	}

	event := &AuditEvent{
		ID:        al.generateEventID(),
		Timestamp: time.Now(),
		Level:     level,
		Category:  "cache",
		Action:    action,
		Resource:  key,
		Success:   success,
		Message:   fmt.Sprintf("Cache operation: %s", action),
		Details:   details,
	}

	al.addContextInfo(ctx, event)
	al.logEvent(event)
}

// LogAuthenticationEvent logs authentication-related events.
func (al *AuditLogger) LogAuthenticationEvent(ctx context.Context, action string, success bool, message string, details map[string]interface{}) {
	level := AuditLevelInfo
	if !success {
		level = AuditLevelError
	}

	event := &AuditEvent{
		ID:        al.generateEventID(),
		Timestamp: time.Now(),
		Level:     level,
		Category:  "authentication",
		Action:    action,
		Success:   success,
		Message:   message,
		Details:   details,
	}

	al.addContextInfo(ctx, event)
	al.logEvent(event)
}

// LogCertificateValidation logs certificate validation events.
func (al *AuditLogger) LogCertificateValidation(ctx context.Context, hostname string, success bool, message string, details map[string]interface{}) {
	level := AuditLevelInfo
	if !success {
		level = AuditLevelError
	}

	event := &AuditEvent{
		ID:        al.generateEventID(),
		Timestamp: time.Now(),
		Level:     level,
		Category:  "tls",
		Action:    "certificate_validation",
		Resource:  hostname,
		Success:   success,
		Message:   message,
		Details:   details,
	}

	al.addContextInfo(ctx, event)
	al.logEvent(event)
}

// LogConfigurationChange logs configuration changes.
func (al *AuditLogger) LogConfigurationChange(ctx context.Context, configSection, action string, details map[string]interface{}) {
	event := &AuditEvent{
		ID:        al.generateEventID(),
		Timestamp: time.Now(),
		Level:     AuditLevelWarning,
		Category:  "configuration",
		Action:    action,
		Resource:  configSection,
		Success:   true,
		Message:   fmt.Sprintf("Configuration change: %s in %s", action, configSection),
		Details:   details,
	}

	al.addContextInfo(ctx, event)
	al.logEvent(event)
}

// addContextInfo extracts relevant information from context and adds it to the event.
func (al *AuditLogger) addContextInfo(ctx context.Context, event *AuditEvent) {
	if ctx == nil {
		return
	}

	// Extract user information if available
	if user := ctx.Value("user"); user != nil {
		if userStr, ok := user.(string); ok {
			event.User = userStr
		}
	}

	// Extract remote IP if available
	if remoteIP := ctx.Value("remote_ip"); remoteIP != nil {
		if ipStr, ok := remoteIP.(string); ok {
			event.RemoteIP = ipStr
		}
	}

	// Extract user agent if available
	if userAgent := ctx.Value("user_agent"); userAgent != nil {
		if uaStr, ok := userAgent.(string); ok {
			event.UserAgent = uaStr
		}
	}
}

// logEvent adds an event to the audit log.
func (al *AuditLogger) logEvent(event *AuditEvent) {
	if !al.config.Enabled {
		return
	}

	// Check if event level meets minimum level requirement
	if !al.shouldLogLevel(event.Level) {
		return
	}

	// Log to console if enabled
	if al.config.EnableConsole {
		al.logToConsole(event)
	}

	// Add to buffer
	al.bufferMux.Lock()
	al.buffer = append(al.buffer, event)
	shouldFlush := len(al.buffer) >= al.config.BufferSize
	al.bufferMux.Unlock()

	// Flush if buffer is full
	if shouldFlush {
		al.flush()
	}
}

// shouldLogLevel checks if an event level should be logged based on minimum level.
func (al *AuditLogger) shouldLogLevel(level AuditLevel) bool {
	levelOrder := map[AuditLevel]int{
		AuditLevelInfo:     1,
		AuditLevelWarning:  2,
		AuditLevelError:    3,
		AuditLevelCritical: 4,
	}

	eventLevelValue := levelOrder[level]
	minLevelValue := levelOrder[al.config.MinLevel]

	return eventLevelValue >= minLevelValue
}

// logToConsole logs an event to console output.
func (al *AuditLogger) logToConsole(event *AuditEvent) {
	logMessage := fmt.Sprintf("[%s] %s - %s: %s", 
		event.Level, event.Timestamp.Format(time.RFC3339), event.Category, event.Message)
	
	switch event.Level {
	case AuditLevelError, AuditLevelCritical:
		log.Printf("SECURITY AUDIT: %s", logMessage)
	default:
		log.Printf("AUDIT: %s", logMessage)
	}
}

// flush writes buffered events to the log file.
func (al *AuditLogger) flush() {
	if !al.config.Enabled || al.logFile == nil {
		return
	}

	al.bufferMux.Lock()
	events := make([]*AuditEvent, len(al.buffer))
	copy(events, al.buffer)
	al.buffer = al.buffer[:0] // Clear buffer
	al.bufferMux.Unlock()

	if len(events) == 0 {
		return
	}

	al.mutex.Lock()
	defer al.mutex.Unlock()

	for _, event := range events {
		eventJSON, err := json.Marshal(event)
		if err != nil {
			log.Printf("Failed to marshal audit event: %v", err)
			continue
		}

		if _, err := al.logFile.WriteString(string(eventJSON) + "\n"); err != nil {
			log.Printf("Failed to write audit event: %v", err)
		}
	}

	// Sync to ensure data is written to disk
	if err := al.logFile.Sync(); err != nil {
		log.Printf("Failed to sync audit log file: %v", err)
	}
}

// backgroundFlush periodically flushes buffered events.
func (al *AuditLogger) backgroundFlush() {
	ticker := time.NewTicker(al.config.FlushInterval)
	defer ticker.Stop()

	for range ticker.C {
		al.flush()
	}
}

// generateEventID generates a unique event ID.
func (al *AuditLogger) generateEventID() string {
	// Simple event ID based on timestamp and random component
	// In production, you might want to use UUID or similar
	timestamp := time.Now().Unix()
	return fmt.Sprintf("audit-%d-%06d", timestamp, timestamp%1000000)
}

// Close closes the audit logger and flushes any remaining events.
func (al *AuditLogger) Close() error {
	if al.config.Enabled {
		// Final flush
		al.flush()

		// Close log file
		if al.logFile != nil {
			return al.logFile.Close()
		}
	}
	return nil
}

// GetAuditStats returns audit logging statistics.
type AuditStats struct {
	EventsLogged     int64     `json:"events_logged"`
	LastEventTime    time.Time `json:"last_event_time"`
	BufferedEvents   int       `json:"buffered_events"`
	LogFileSize      int64     `json:"log_file_size"`
	ConfigEnabled    bool      `json:"config_enabled"`
}

// GetStats returns current audit logging statistics.
func (al *AuditLogger) GetStats() (*AuditStats, error) {
	stats := &AuditStats{
		ConfigEnabled: al.config.Enabled,
	}

	al.bufferMux.Lock()
	stats.BufferedEvents = len(al.buffer)
	if len(al.buffer) > 0 {
		stats.LastEventTime = al.buffer[len(al.buffer)-1].Timestamp
	}
	al.bufferMux.Unlock()

	// Get log file size if available
	if al.logFile != nil {
		if fileInfo, err := al.logFile.Stat(); err == nil {
			stats.LogFileSize = fileInfo.Size()
		}
	}

	return stats, nil
}