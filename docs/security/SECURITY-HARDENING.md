# MSBuild Manager - Security Hardening Documentation

## Overview

This document provides comprehensive information about the security hardening measures implemented in MSBuild Manager's download functionality. The security framework protects against common vulnerabilities and provides enterprise-grade security for tool downloads and management.

## Security Architecture

### Defense in Depth Strategy

The security implementation follows a defense-in-depth approach with multiple layers:

1. **Input Validation Layer** - Validates all external inputs
2. **Network Security Layer** - Secure HTTP communications and certificate validation
3. **Authentication Layer** - Secure credential management
4. **Authorization Layer** - Rate limiting and access control
5. **Data Integrity Layer** - Checksum and signature verification
6. **File System Security Layer** - Safe file operations and path validation
7. **Audit and Monitoring Layer** - Comprehensive security logging

### Security Components

#### 1. URL and Input Validation (`internal/security/validator.go`)

**Features:**
- URL whitelist enforcement (only Microsoft and configured Nexus domains)
- HTTPS-only connections
- Path traversal prevention
- Input sanitization and length limits
- Suspicious pattern detection (double encoding, encoded traversal)

**Protection Against:**
- Server-Side Request Forgery (SSRF)
- Path traversal attacks
- URL injection
- Malicious redirects

**Configuration:**
```yaml
security:
  url_validation:
    enabled: true
    max_url_length: 2048
    allowed_schemes: ["https"]
    allowed_hosts:
      - "download.microsoft.com"
      - "aka.ms"
      - "dotnetcli.azureedge.net"
```

#### 2. TLS Security (`internal/security/tls.go`)

**Features:**
- Minimum TLS 1.2 enforcement
- Strong cipher suite selection
- Certificate pinning for Microsoft domains
- Certificate validation callbacks
- HTTPS-only transport wrapper

**Protection Against:**
- Man-in-the-middle attacks
- Certificate spoofing
- Protocol downgrade attacks
- Weak cipher exploitation

**Implementation:**
```go
// Secure TLS configuration
config := &tls.Config{
    MinVersion:     tls.VersionTLS12,
    CipherSuites:   securecipher suites,
    CurvePreferences: secureCurves,
    VerifyPeerCertificate: certificateValidator,
}
```

#### 3. Cryptographic Verification (`internal/security/crypto.go`)

**Features:**
- SHA256/SHA512 checksum verification
- Microsoft Authenticode signature validation framework
- Secure random number generation
- Data integrity validation

**Protection Against:**
- File tampering
- Supply chain attacks
- Data corruption
- Malicious file substitution

**Usage:**
```go
// Verify download integrity
metadata := DownloadMetadata{
    ExpectedChecksum: "sha256:...",
    ExpectedSize:    1024000,
    Source:         "microsoft",
}
err := integrityValidator.ValidateDownload(filePath, metadata)
```

#### 4. Secure Credential Management (`internal/security/credentials.go`)

**Features:**
- AES-256-GCM encryption for stored credentials
- PBKDF2 key derivation with strong salting
- Environment variable credential support
- Secure configuration validation
- Plaintext credential detection

**Protection Against:**
- Credential exposure
- Configuration file attacks
- Password storage vulnerabilities
- Unauthorized access

**Implementation:**
```go
// Store encrypted credentials
credStore := NewCredentialStore(masterPassword, auditLogger)
credID, err := credStore.StoreCredential(ctx, "nexus", username, password)
```

#### 5. Rate Limiting and Abuse Prevention (`internal/security/ratelimit.go`)

**Features:**
- Per-client request rate limiting
- Global rate limiting
- Concurrent operation limiting
- Bandwidth usage limiting
- Automatic client banning for violations

**Protection Against:**
- Denial of Service (DoS) attacks
- Resource exhaustion
- Brute force attacks
- Bandwidth abuse

**Configuration:**
```yaml
rate_limiting:
  requests_per_minute: 60
  requests_per_hour: 1000
  downloads_per_hour: 50
  max_concurrent_downloads: 5
  max_download_size_per_hour: 10737418240  # 10GB
  violation_threshold: 5
  ban_duration: 3600  # 1 hour
```

#### 6. Security Auditing (`internal/security/audit.go`)

**Features:**
- Comprehensive security event logging
- JSON-formatted audit logs
- Real-time security violation detection
- Configurable log levels and retention
- Performance metrics and statistics

**Events Logged:**
- Download attempts and results
- Authentication events
- Certificate validation
- Security violations
- Configuration changes
- Cache operations

**Log Format:**
```json
{
  "id": "audit-1691234567-123456",
  "timestamp": "2025-01-15T10:30:00Z",
  "level": "INFO",
  "category": "download",
  "action": "download_attempt",
  "resource": "dotnet-8.0.0",
  "success": true,
  "message": "Attempting to download dotnet 8.0.0 from microsoft",
  "details": {
    "tool": "dotnet",
    "version": "8.0.0",
    "source": "microsoft",
    "url": "https://download.microsoft.com/..."
  }
}
```

## Secure Download Flow

### 1. Request Validation

```go
// Input validation
err := validateDownloadRequest(req)
if err != nil {
    auditLogger.LogSecurityViolation(ctx, "download", "invalid_request", 
        resource, err.Error(), details)
    return err
}
```

### 2. Rate Limiting Check

```go
// Check rate limits
err := rateLimiter.CheckRateLimit(ctx, clientIP, "download")
if err != nil {
    return fmt.Errorf("rate limit exceeded: %w", err)
}
```

### 3. URL Security Validation

```go
// Validate download URL
validatedURL, err := urlValidator.ValidateURL(downloadURL)
if err != nil {
    return fmt.Errorf("invalid download URL: %w", err)
}
```

### 4. Secure HTTP Download

```go
// Use secure HTTP client with TLS validation
httpClient := security.NewSecureHTTPClient(timeout)
httpClient = security.WrapWithHTTPSOnly(httpClient)
```

### 5. Content Validation

```go
// Validate response content
err := validateDownloadResponse(ctx, resp, tool, version)
if err != nil {
    return fmt.Errorf("download validation failed: %w", err)
}
```

### 6. Integrity Verification

```go
// Verify file integrity
checksum, err := checksumVerifier.CalculateChecksum(resp.Data)
if err != nil {
    return fmt.Errorf("checksum calculation failed: %w", err)
}
```

### 7. Secure File Storage

```go
// Sanitize filename and validate path
safeFilename, err := pathValidator.SanitizeFilename(resp.Filename)
safePath, err := pathValidator.ValidatePath(destPath)
```

### 8. Secure Extraction

```go
// Extract with security validations
err := extractor.SecureExtractZip(data, destDir, extractSanitizer)
if err != nil {
    return fmt.Errorf("secure extraction failed: %w", err)
}
```

## Security Configuration

### Enterprise Security Settings

```yaml
security:
  # Enable all security features
  enable_url_validation: true
  enable_path_validation: true
  enable_content_validation: true
  enable_certificate_pinning: true
  
  # Download limits
  max_download_size: 2147483648  # 2GB
  max_cache_size: 10737418240    # 10GB
  max_cache_age: 24              # hours
  
  # TLS settings
  min_tls_version: "1.2"
  enable_cert_pinning: true
  
  # Rate limiting
  enable_rate_limiting: true
  requests_per_minute: 60
  downloads_per_hour: 50
  max_concurrent: 5
  
  # Audit logging
  audit:
    enabled: true
    log_file: "logs/security-audit.json"
    min_level: "INFO"
    max_file_size: 104857600  # 100MB
    retention_days: 30
```

### Security Levels

#### Strict Mode (Recommended for Production)
- All security features enabled
- Certificate pinning enforced
- Strict rate limiting
- Comprehensive audit logging
- File signature validation

#### Normal Mode
- Core security features enabled
- Moderate rate limiting
- Basic audit logging
- Checksum validation

#### Permissive Mode (Development Only)
- Minimal security features
- Relaxed rate limiting
- Basic logging
- Not recommended for production

## Threat Mitigation

### Supply Chain Attack Protection

1. **URL Whitelisting** - Only allows downloads from trusted Microsoft domains
2. **Certificate Pinning** - Prevents certificate spoofing attacks
3. **Checksum Verification** - Detects file tampering
4. **Signature Validation** - Verifies Microsoft's digital signatures
5. **Source Validation** - Ensures downloads come from expected sources

### Network Security

1. **HTTPS Enforcement** - All connections use encrypted transport
2. **TLS Configuration** - Strong cipher suites and protocol versions
3. **Certificate Validation** - Comprehensive certificate chain validation
4. **Redirect Security** - Safe handling of HTTP redirects

### File System Security

1. **Path Validation** - Prevents directory traversal attacks
2. **Filename Sanitization** - Removes dangerous characters
3. **Secure Extraction** - Validates all paths during archive extraction
4. **File Permissions** - Sets secure permissions on created files
5. **Disk Space Protection** - Prevents disk space exhaustion

### Access Control

1. **Rate Limiting** - Prevents abuse and DoS attacks
2. **Concurrency Control** - Limits simultaneous operations
3. **Bandwidth Control** - Prevents bandwidth abuse
4. **Client Tracking** - Monitors per-client activity
5. **Automatic Banning** - Temporarily blocks abusive clients

## Monitoring and Alerting

### Security Events to Monitor

1. **High-Severity Events:**
   - Certificate validation failures
   - Checksum verification failures
   - Path traversal attempts
   - Rate limit violations

2. **Medium-Severity Events:**
   - Download failures
   - Cache operation failures
   - Configuration changes
   - Authentication failures

3. **Low-Severity Events:**
   - Successful downloads
   - Cache hits/misses
   - Normal operations

### Log Analysis

```bash
# Monitor security violations
grep '"level":"CRITICAL"' logs/security-audit.json

# Check rate limit violations
grep '"action":"limit_exceeded"' logs/security-audit.json

# Monitor download failures
grep '"action":"download_failure"' logs/security-audit.json

# Track certificate issues
grep '"category":"tls"' logs/security-audit.json
```

### Metrics and KPIs

- Security violations per hour
- Download success/failure rates
- Average response times
- Bandwidth usage patterns
- Certificate validation statistics

## Incident Response

### Security Violation Response

1. **Immediate Actions:**
   - Log the violation with full context
   - Block the client if threshold exceeded
   - Alert security team if critical

2. **Investigation:**
   - Review audit logs for patterns
   - Check file integrity
   - Validate certificates
   - Analyze network traffic

3. **Recovery:**
   - Remove compromised files
   - Update security policies
   - Patch vulnerabilities
   - Restore from clean backups

### Emergency Procedures

```bash
# Emergency disable downloads
export DISABLE_DOWNLOADS=true

# Clear potentially compromised cache
rm -rf /path/to/cache/*

# Rotate certificates
# Update pinned certificate fingerprints

# Reset rate limit counters
# Clear rate limiter state
```

## Security Best Practices

### Deployment

1. **Use HTTPS-only configurations**
2. **Enable all security features in production**
3. **Configure strong rate limits**
4. **Set up monitoring and alerting**
5. **Regularly update certificate pins**
6. **Implement log rotation and retention**

### Maintenance

1. **Regular security audits**
2. **Certificate expiration monitoring**
3. **Log analysis and threat hunting**
4. **Security patch management**
5. **Configuration validation**
6. **Backup and recovery testing**

### Development

1. **Security testing in CI/CD pipelines**
2. **Code security reviews**
3. **Dependency vulnerability scanning**
4. **Security configuration validation**
5. **Penetration testing**

## Compliance

### Standards Compliance

- **OWASP Top 10** - Addresses injection, broken authentication, sensitive data exposure
- **NIST Cybersecurity Framework** - Implements identify, protect, detect, respond, recover
- **ISO 27001** - Information security management system requirements
- **CIS Controls** - Critical security controls implementation

### Audit Requirements

- **Access logging** - All download attempts logged
- **Integrity verification** - File checksums recorded
- **Authentication tracking** - Credential usage monitored
- **Configuration changes** - Security settings modifications logged
- **Incident documentation** - Security violations recorded with context

## Troubleshooting

### Common Security Issues

1. **Certificate Validation Failures**
   - Check certificate expiration
   - Verify certificate chain
   - Update certificate pins
   - Check system time

2. **Rate Limit Exceeded**
   - Review client request patterns
   - Adjust rate limit settings
   - Check for automated tools
   - Investigate potential DoS

3. **Checksum Verification Failures**
   - Verify file integrity
   - Check network connectivity
   - Validate download source
   - Clear cache and retry

4. **Path Validation Errors**
   - Check filename characters
   - Validate destination paths
   - Review path length limits
   - Inspect archive contents

### Debug Commands

```bash
# Test URL validation
curl -v https://download.microsoft.com/test

# Check certificate details
openssl s_client -connect download.microsoft.com:443 -servername download.microsoft.com

# Validate file checksum
sha256sum downloaded-file.zip

# Check audit logs
tail -f logs/security-audit.json | jq '.'
```

## Security Updates

### Regular Update Schedule

- **Weekly:** Security log review and analysis
- **Monthly:** Certificate expiration checks
- **Quarterly:** Security configuration review
- **Annually:** Comprehensive security audit

### Update Procedures

1. **Test updates in staging environment**
2. **Validate security configuration**
3. **Update documentation**
4. **Deploy with monitoring**
5. **Verify security controls**

For additional support or security questions, consult the security team or refer to the enterprise security policies.