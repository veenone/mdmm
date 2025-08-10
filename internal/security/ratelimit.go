// Package security/ratelimit provides rate limiting and abuse prevention
// for download operations and API requests.
package security

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"
)

// RateLimiter provides rate limiting functionality.
type RateLimiter struct {
	requests      map[string]*RequestCounter
	globalCounter *RequestCounter
	config        *RateLimitConfig
	mutex         sync.RWMutex
	auditLogger   *AuditLogger
}

// RequestCounter tracks request counts and timing.
type RequestCounter struct {
	Count       int64     `json:"count"`
	WindowStart time.Time `json:"window_start"`
	LastRequest time.Time `json:"last_request"`
	Violations  int       `json:"violations"`
}

// RateLimitConfig holds rate limiting configuration.
type RateLimitConfig struct {
	// Per-client limits
	RequestsPerMinute    int           `json:"requests_per_minute"`
	RequestsPerHour      int           `json:"requests_per_hour"`
	RequestsPerDay       int           `json:"requests_per_day"`
	
	// Global limits
	GlobalRequestsPerMinute int        `json:"global_requests_per_minute"`
	GlobalRequestsPerHour   int        `json:"global_requests_per_hour"`
	
	// Download-specific limits
	DownloadsPerHour        int        `json:"downloads_per_hour"`
	MaxConcurrentDownloads  int        `json:"max_concurrent_downloads"`
	MaxDownloadSizePerHour  int64      `json:"max_download_size_per_hour"` // bytes
	
	// Violation handling
	ViolationThreshold      int        `json:"violation_threshold"`
	BanDuration            time.Duration `json:"ban_duration"`
	
	// Window settings
	WindowSize             time.Duration `json:"window_size"`
	CleanupInterval        time.Duration `json:"cleanup_interval"`
}

// DefaultRateLimitConfig returns a default rate limiting configuration.
func DefaultRateLimitConfig() *RateLimitConfig {
	return &RateLimitConfig{
		RequestsPerMinute:       60,
		RequestsPerHour:         1000,
		RequestsPerDay:          10000,
		GlobalRequestsPerMinute: 1000,
		GlobalRequestsPerHour:   10000,
		DownloadsPerHour:        50,
		MaxConcurrentDownloads:  5,
		MaxDownloadSizePerHour:  10 * 1024 * 1024 * 1024, // 10GB
		ViolationThreshold:      5,
		BanDuration:            time.Hour,
		WindowSize:             time.Hour,
		CleanupInterval:        15 * time.Minute,
	}
}

// NewRateLimiter creates a new rate limiter.
func NewRateLimiter(config *RateLimitConfig, auditLogger *AuditLogger) *RateLimiter {
	if config == nil {
		config = DefaultRateLimitConfig()
	}

	rl := &RateLimiter{
		requests:      make(map[string]*RequestCounter),
		globalCounter: &RequestCounter{WindowStart: time.Now()},
		config:        config,
		auditLogger:   auditLogger,
	}

	// Start cleanup routine
	go rl.cleanupRoutine()

	return rl
}

// CheckRateLimit checks if a request is allowed based on rate limits.
func (rl *RateLimiter) CheckRateLimit(ctx context.Context, clientIP, action string) error {
	rl.mutex.Lock()
	defer rl.mutex.Unlock()

	now := time.Now()
	clientKey := rl.getClientKey(clientIP, action)

	// Check global rate limit first
	if err := rl.checkGlobalLimit(ctx, now, action); err != nil {
		return err
	}

	// Get or create client counter
	counter, exists := rl.requests[clientKey]
	if !exists {
		counter = &RequestCounter{
			WindowStart: now,
			Count:       0,
			Violations:  0,
		}
		rl.requests[clientKey] = counter
	}

	// Check if client is currently banned
	if rl.isClientBanned(counter, now) {
		if rl.auditLogger != nil {
			rl.auditLogger.LogSecurityViolation(ctx, "rate_limit", "banned_client_request", clientIP,
				fmt.Sprintf("Request from banned client: %s", clientIP),
				map[string]interface{}{
					"client_ip": clientIP,
					"action":    action,
					"violations": counter.Violations,
				})
		}
		return fmt.Errorf("client is temporarily banned due to rate limit violations")
	}

	// Reset window if needed
	if now.Sub(counter.WindowStart) > rl.config.WindowSize {
		counter.Count = 0
		counter.WindowStart = now
	}

	// Check rate limits based on action
	if err := rl.checkClientLimits(ctx, counter, clientIP, action, now); err != nil {
		counter.Violations++
		if rl.auditLogger != nil {
			rl.auditLogger.LogSecurityViolation(ctx, "rate_limit", "limit_exceeded", clientIP,
				fmt.Sprintf("Rate limit exceeded for client %s: %v", clientIP, err),
				map[string]interface{}{
					"client_ip":  clientIP,
					"action":     action,
					"count":      counter.Count,
					"violations": counter.Violations,
				})
		}
		return err
	}

	// Update counters
	counter.Count++
	counter.LastRequest = now

	return nil
}

// checkGlobalLimit checks global rate limits.
func (rl *RateLimiter) checkGlobalLimit(ctx context.Context, now time.Time, action string) error {
	// Reset global window if needed
	if now.Sub(rl.globalCounter.WindowStart) > time.Minute {
		rl.globalCounter.Count = 0
		rl.globalCounter.WindowStart = now
	}

	// Check global per-minute limit
	if rl.globalCounter.Count >= int64(rl.config.GlobalRequestsPerMinute) {
		if rl.auditLogger != nil {
			rl.auditLogger.LogSecurityViolation(ctx, "rate_limit", "global_limit_exceeded", "system",
				"Global rate limit exceeded",
				map[string]interface{}{
					"action":      action,
					"global_count": rl.globalCounter.Count,
					"limit":       rl.config.GlobalRequestsPerMinute,
				})
		}
		return fmt.Errorf("global rate limit exceeded: %d requests per minute", rl.config.GlobalRequestsPerMinute)
	}

	rl.globalCounter.Count++
	return nil
}

// checkClientLimits checks per-client rate limits.
func (rl *RateLimiter) checkClientLimits(ctx context.Context, counter *RequestCounter, clientIP, action string, now time.Time) error {
	switch action {
	case "download":
		return rl.checkDownloadLimits(counter, clientIP)
	case "api":
		return rl.checkAPILimits(counter, clientIP)
	default:
		return rl.checkDefaultLimits(counter, clientIP)
	}
}

// checkDownloadLimits checks download-specific rate limits.
func (rl *RateLimiter) checkDownloadLimits(counter *RequestCounter, clientIP string) error {
	if counter.Count >= int64(rl.config.DownloadsPerHour) {
		return fmt.Errorf("download rate limit exceeded: %d downloads per hour for client %s",
			rl.config.DownloadsPerHour, clientIP)
	}
	return nil
}

// checkAPILimits checks API-specific rate limits.
func (rl *RateLimiter) checkAPILimits(counter *RequestCounter, clientIP string) error {
	windowDuration := time.Since(counter.WindowStart)
	
	// Check requests per minute
	if windowDuration < time.Minute && counter.Count >= int64(rl.config.RequestsPerMinute) {
		return fmt.Errorf("API rate limit exceeded: %d requests per minute for client %s",
			rl.config.RequestsPerMinute, clientIP)
	}
	
	// Check requests per hour
	if windowDuration < time.Hour && counter.Count >= int64(rl.config.RequestsPerHour) {
		return fmt.Errorf("API rate limit exceeded: %d requests per hour for client %s",
			rl.config.RequestsPerHour, clientIP)
	}
	
	return nil
}

// checkDefaultLimits checks default rate limits.
func (rl *RateLimiter) checkDefaultLimits(counter *RequestCounter, clientIP string) error {
	if counter.Count >= int64(rl.config.RequestsPerMinute) {
		return fmt.Errorf("rate limit exceeded: %d requests per minute for client %s",
			rl.config.RequestsPerMinute, clientIP)
	}
	return nil
}

// isClientBanned checks if a client is currently banned.
func (rl *RateLimiter) isClientBanned(counter *RequestCounter, now time.Time) bool {
	if counter.Violations >= rl.config.ViolationThreshold {
		timeSinceLastViolation := now.Sub(counter.LastRequest)
		return timeSinceLastViolation < rl.config.BanDuration
	}
	return false
}

// getClientKey generates a key for client tracking.
func (rl *RateLimiter) getClientKey(clientIP, action string) string {
	return fmt.Sprintf("%s:%s", clientIP, action)
}

// cleanupRoutine periodically cleans up old entries.
func (rl *RateLimiter) cleanupRoutine() {
	ticker := time.NewTicker(rl.config.CleanupInterval)
	defer ticker.Stop()

	for range ticker.C {
		rl.cleanup()
	}
}

// cleanup removes old entries to prevent memory leaks.
func (rl *RateLimiter) cleanup() {
	rl.mutex.Lock()
	defer rl.mutex.Unlock()

	now := time.Now()
	cutoff := now.Add(-2 * rl.config.WindowSize) // Keep entries for 2 window sizes

	for key, counter := range rl.requests {
		if counter.LastRequest.Before(cutoff) {
			delete(rl.requests, key)
		}
	}
}

// ConcurrencyLimiter manages concurrent operation limits.
type ConcurrencyLimiter struct {
	activeOperations map[string]int
	maxConcurrent    int
	mutex           sync.RWMutex
	auditLogger     *AuditLogger
}

// NewConcurrencyLimiter creates a new concurrency limiter.
func NewConcurrencyLimiter(maxConcurrent int, auditLogger *AuditLogger) *ConcurrencyLimiter {
	return &ConcurrencyLimiter{
		activeOperations: make(map[string]int),
		maxConcurrent:    maxConcurrent,
		auditLogger:      auditLogger,
	}
}

// AcquireSlot acquires a slot for a concurrent operation.
func (cl *ConcurrencyLimiter) AcquireSlot(ctx context.Context, clientIP, operation string) error {
	cl.mutex.Lock()
	defer cl.mutex.Unlock()

	key := fmt.Sprintf("%s:%s", clientIP, operation)
	current := cl.activeOperations[key]

	if current >= cl.maxConcurrent {
		if cl.auditLogger != nil {
			cl.auditLogger.LogSecurityViolation(ctx, "concurrency", "limit_exceeded", clientIP,
				fmt.Sprintf("Concurrent operation limit exceeded for %s", clientIP),
				map[string]interface{}{
					"client_ip":       clientIP,
					"operation":       operation,
					"current_count":   current,
					"max_concurrent":  cl.maxConcurrent,
				})
		}
		return fmt.Errorf("concurrent operation limit exceeded: %d for client %s", cl.maxConcurrent, clientIP)
	}

	cl.activeOperations[key]++
	return nil
}

// ReleaseSlot releases a slot for a concurrent operation.
func (cl *ConcurrencyLimiter) ReleaseSlot(clientIP, operation string) {
	cl.mutex.Lock()
	defer cl.mutex.Unlock()

	key := fmt.Sprintf("%s:%s", clientIP, operation)
	if current := cl.activeOperations[key]; current > 0 {
		cl.activeOperations[key]--
		if cl.activeOperations[key] == 0 {
			delete(cl.activeOperations, key)
		}
	}
}

// GetStats returns current concurrency statistics.
func (cl *ConcurrencyLimiter) GetStats() map[string]int {
	cl.mutex.RLock()
	defer cl.mutex.RUnlock()

	stats := make(map[string]int)
	for key, count := range cl.activeOperations {
		stats[key] = count
	}

	return stats
}

// BandwidthLimiter manages bandwidth usage limits.
type BandwidthLimiter struct {
	usage       map[string]*BandwidthUsage
	config      *BandwidthLimitConfig
	mutex       sync.RWMutex
	auditLogger *AuditLogger
}

// BandwidthUsage tracks bandwidth usage per client.
type BandwidthUsage struct {
	BytesUsed   int64     `json:"bytes_used"`
	WindowStart time.Time `json:"window_start"`
	LastUpdate  time.Time `json:"last_update"`
}

// BandwidthLimitConfig holds bandwidth limiting configuration.
type BandwidthLimitConfig struct {
	MaxBytesPerHour int64         `json:"max_bytes_per_hour"`
	MaxBytesPerDay  int64         `json:"max_bytes_per_day"`
	WindowSize      time.Duration `json:"window_size"`
}

// DefaultBandwidthLimitConfig returns default bandwidth limits.
func DefaultBandwidthLimitConfig() *BandwidthLimitConfig {
	return &BandwidthLimitConfig{
		MaxBytesPerHour: 5 * 1024 * 1024 * 1024,  // 5GB per hour
		MaxBytesPerDay:  50 * 1024 * 1024 * 1024, // 50GB per day
		WindowSize:      time.Hour,
	}
}

// NewBandwidthLimiter creates a new bandwidth limiter.
func NewBandwidthLimiter(config *BandwidthLimitConfig, auditLogger *AuditLogger) *BandwidthLimiter {
	if config == nil {
		config = DefaultBandwidthLimitConfig()
	}

	return &BandwidthLimiter{
		usage:       make(map[string]*BandwidthUsage),
		config:      config,
		auditLogger: auditLogger,
	}
}

// CheckBandwidthLimit checks if a download would exceed bandwidth limits.
func (bl *BandwidthLimiter) CheckBandwidthLimit(ctx context.Context, clientIP string, downloadSize int64) error {
	bl.mutex.Lock()
	defer bl.mutex.Unlock()

	now := time.Now()
	usage, exists := bl.usage[clientIP]
	if !exists {
		usage = &BandwidthUsage{
			BytesUsed:   0,
			WindowStart: now,
			LastUpdate:  now,
		}
		bl.usage[clientIP] = usage
	}

	// Reset window if needed
	if now.Sub(usage.WindowStart) > bl.config.WindowSize {
		usage.BytesUsed = 0
		usage.WindowStart = now
	}

	// Check if adding this download would exceed limits
	projectedUsage := usage.BytesUsed + downloadSize
	if projectedUsage > bl.config.MaxBytesPerHour {
		if bl.auditLogger != nil {
			bl.auditLogger.LogSecurityViolation(ctx, "bandwidth", "limit_exceeded", clientIP,
				fmt.Sprintf("Bandwidth limit would be exceeded for client %s", clientIP),
				map[string]interface{}{
					"client_ip":        clientIP,
					"current_usage":    usage.BytesUsed,
					"download_size":    downloadSize,
					"projected_usage":  projectedUsage,
					"limit":           bl.config.MaxBytesPerHour,
				})
		}
		return fmt.Errorf("bandwidth limit would be exceeded: %d bytes for client %s",
			bl.config.MaxBytesPerHour, clientIP)
	}

	return nil
}

// RecordBandwidthUsage records actual bandwidth usage.
func (bl *BandwidthLimiter) RecordBandwidthUsage(clientIP string, bytesUsed int64) {
	bl.mutex.Lock()
	defer bl.mutex.Unlock()

	now := time.Now()
	usage, exists := bl.usage[clientIP]
	if !exists {
		usage = &BandwidthUsage{
			BytesUsed:   0,
			WindowStart: now,
		}
		bl.usage[clientIP] = usage
	}

	usage.BytesUsed += bytesUsed
	usage.LastUpdate = now
}

// GetClientIP extracts client IP from context or returns default.
func GetClientIP(ctx context.Context) string {
	if ctx == nil {
		return "unknown"
	}

	// Try to get IP from context
	if ip := ctx.Value("client_ip"); ip != nil {
		if ipStr, ok := ip.(string); ok {
			return ipStr
		}
	}

	// Try to get from remote address
	if remoteAddr := ctx.Value("remote_addr"); remoteAddr != nil {
		if addrStr, ok := remoteAddr.(string); ok {
			if host, _, err := net.SplitHostPort(addrStr); err == nil {
				return host
			}
			return addrStr
		}
	}

	return "127.0.0.1" // Default to localhost
}