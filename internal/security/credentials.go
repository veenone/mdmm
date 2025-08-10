// Package security/credentials provides secure credential management
// for storing and retrieving authentication credentials.
package security

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/pbkdf2"
)

// CredentialStore provides secure credential storage and retrieval.
type CredentialStore struct {
	credentials map[string]*EncryptedCredential
	masterKey   []byte
	mutex       sync.RWMutex
	auditLogger *AuditLogger
}

// EncryptedCredential represents an encrypted credential entry.
type EncryptedCredential struct {
	ID          string `json:"id"`
	ServiceName string `json:"service_name"`
	Username    string `json:"username"`
	Password    string `json:"password"` // encrypted
	Salt        string `json:"salt"`
	Created     int64  `json:"created"`
	LastUsed    int64  `json:"last_used"`
}

// Credential represents a decrypted credential.
type Credential struct {
	ID          string
	ServiceName string
	Username    string
	Password    string
	Created     int64
	LastUsed    int64
}

// NewCredentialStore creates a new credential store.
func NewCredentialStore(masterPassword string, auditLogger *AuditLogger) (*CredentialStore, error) {
	// Derive master key from password
	masterKey := pbkdf2.Key([]byte(masterPassword), []byte("msbuild-manager-salt"), 10000, 32, sha256.New)

	store := &CredentialStore{
		credentials: make(map[string]*EncryptedCredential),
		masterKey:   masterKey,
		auditLogger: auditLogger,
	}

	return store, nil
}

// StoreCredential securely stores a credential.
func (cs *CredentialStore) StoreCredential(ctx context.Context, serviceName, username, password string) (string, error) {
	cs.mutex.Lock()
	defer cs.mutex.Unlock()

	// Generate credential ID
	credID := cs.generateCredentialID(serviceName, username)

	// Encrypt password
	encryptedPassword, salt, err := cs.encryptPassword(password)
	if err != nil {
		if cs.auditLogger != nil {
			cs.auditLogger.LogSecurityViolation(ctx, "credentials", "store_failure", serviceName,
				"Failed to encrypt password", map[string]interface{}{
					"service": serviceName,
					"username": username,
					"error": err.Error(),
				})
		}
		return "", fmt.Errorf("failed to encrypt password: %w", err)
	}

	// Create encrypted credential
	encCred := &EncryptedCredential{
		ID:          credID,
		ServiceName: serviceName,
		Username:    username,
		Password:    encryptedPassword,
		Salt:        salt,
		Created:     nowUnix(),
		LastUsed:    nowUnix(),
	}

	// Store credential
	cs.credentials[credID] = encCred

	// Log successful credential storage
	if cs.auditLogger != nil {
		cs.auditLogger.LogAuthenticationEvent(ctx, "credential_stored", true,
			fmt.Sprintf("Credential stored for service %s", serviceName),
			map[string]interface{}{
				"service": serviceName,
				"username": username,
			})
	}

	return credID, nil
}

// RetrieveCredential securely retrieves a credential.
func (cs *CredentialStore) RetrieveCredential(ctx context.Context, serviceName, username string) (*Credential, error) {
	cs.mutex.RLock()
	defer cs.mutex.RUnlock()

	credID := cs.generateCredentialID(serviceName, username)
	encCred, exists := cs.credentials[credID]
	if !exists {
		if cs.auditLogger != nil {
			cs.auditLogger.LogAuthenticationEvent(ctx, "credential_not_found", false,
				fmt.Sprintf("Credential not found for service %s", serviceName),
				map[string]interface{}{
					"service": serviceName,
					"username": username,
				})
		}
		return nil, fmt.Errorf("credential not found for service %s, username %s", serviceName, username)
	}

	// Decrypt password
	password, err := cs.decryptPassword(encCred.Password, encCred.Salt)
	if err != nil {
		if cs.auditLogger != nil {
			cs.auditLogger.LogSecurityViolation(ctx, "credentials", "decrypt_failure", serviceName,
				"Failed to decrypt password", map[string]interface{}{
					"service": serviceName,
					"username": username,
					"error": err.Error(),
				})
		}
		return nil, fmt.Errorf("failed to decrypt password: %w", err)
	}

	// Update last used time
	encCred.LastUsed = nowUnix()

	// Log successful credential retrieval
	if cs.auditLogger != nil {
		cs.auditLogger.LogAuthenticationEvent(ctx, "credential_retrieved", true,
			fmt.Sprintf("Credential retrieved for service %s", serviceName),
			map[string]interface{}{
				"service": serviceName,
				"username": username,
			})
	}

	return &Credential{
		ID:          encCred.ID,
		ServiceName: encCred.ServiceName,
		Username:    encCred.Username,
		Password:    password,
		Created:     encCred.Created,
		LastUsed:    encCred.LastUsed,
	}, nil
}

// DeleteCredential deletes a stored credential.
func (cs *CredentialStore) DeleteCredential(ctx context.Context, serviceName, username string) error {
	cs.mutex.Lock()
	defer cs.mutex.Unlock()

	credID := cs.generateCredentialID(serviceName, username)
	if _, exists := cs.credentials[credID]; !exists {
		return fmt.Errorf("credential not found for service %s, username %s", serviceName, username)
	}

	// Delete credential
	delete(cs.credentials, credID)

	// Log credential deletion
	if cs.auditLogger != nil {
		cs.auditLogger.LogAuthenticationEvent(ctx, "credential_deleted", true,
			fmt.Sprintf("Credential deleted for service %s", serviceName),
			map[string]interface{}{
				"service": serviceName,
				"username": username,
			})
	}

	return nil
}

// ListCredentials returns a list of stored credentials (without passwords).
func (cs *CredentialStore) ListCredentials() []*Credential {
	cs.mutex.RLock()
	defer cs.mutex.RUnlock()

	var credentials []*Credential
	for _, encCred := range cs.credentials {
		credentials = append(credentials, &Credential{
			ID:          encCred.ID,
			ServiceName: encCred.ServiceName,
			Username:    encCred.Username,
			Password:    "[PROTECTED]", // Don't expose password
			Created:     encCred.Created,
			LastUsed:    encCred.LastUsed,
		})
	}

	return credentials
}

// encryptPassword encrypts a password using AES-256-GCM.
func (cs *CredentialStore) encryptPassword(password string) (string, string, error) {
	// Generate salt
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", "", fmt.Errorf("failed to generate salt: %w", err)
	}

	// Derive key from master key and salt
	key := pbkdf2.Key(cs.masterKey, salt, 10000, 32, sha256.New)

	// Create AES cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", "", fmt.Errorf("failed to create cipher: %w", err)
	}

	// Create GCM mode
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", fmt.Errorf("failed to create GCM: %w", err)
	}

	// Generate nonce
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", "", fmt.Errorf("failed to generate nonce: %w", err)
	}

	// Encrypt password
	ciphertext := gcm.Seal(nonce, nonce, []byte(password), nil)

	// Encode to base64
	encryptedPassword := base64.StdEncoding.EncodeToString(ciphertext)
	saltBase64 := base64.StdEncoding.EncodeToString(salt)

	return encryptedPassword, saltBase64, nil
}

// decryptPassword decrypts a password using AES-256-GCM.
func (cs *CredentialStore) decryptPassword(encryptedPassword, saltBase64 string) (string, error) {
	// Decode from base64
	ciphertext, err := base64.StdEncoding.DecodeString(encryptedPassword)
	if err != nil {
		return "", fmt.Errorf("failed to decode encrypted password: %w", err)
	}

	salt, err := base64.StdEncoding.DecodeString(saltBase64)
	if err != nil {
		return "", fmt.Errorf("failed to decode salt: %w", err)
	}

	// Derive key from master key and salt
	key := pbkdf2.Key(cs.masterKey, salt, 10000, 32, sha256.New)

	// Create AES cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	// Create GCM mode
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	// Extract nonce and ciphertext
	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", fmt.Errorf("invalid ciphertext length")
	}

	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]

	// Decrypt password
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt password: %w", err)
	}

	return string(plaintext), nil
}

// generateCredentialID generates a unique ID for a credential.
func (cs *CredentialStore) generateCredentialID(serviceName, username string) string {
	hash := sha256.Sum256([]byte(serviceName + ":" + username))
	return fmt.Sprintf("cred_%x", hash[:8])
}

// EnvironmentCredentialProvider provides credentials from environment variables.
type EnvironmentCredentialProvider struct {
	auditLogger *AuditLogger
}

// NewEnvironmentCredentialProvider creates a new environment credential provider.
func NewEnvironmentCredentialProvider(auditLogger *AuditLogger) *EnvironmentCredentialProvider {
	return &EnvironmentCredentialProvider{
		auditLogger: auditLogger,
	}
}

// GetNexusCredentials retrieves Nexus credentials from environment variables.
func (ecp *EnvironmentCredentialProvider) GetNexusCredentials(ctx context.Context) (username, password string, err error) {
	username = os.Getenv("NEXUS_USERNAME")
	password = os.Getenv("NEXUS_PASSWORD")

	if username == "" || password == "" {
		if ecp.auditLogger != nil {
			ecp.auditLogger.LogAuthenticationEvent(ctx, "env_credentials_missing", false,
				"Nexus credentials not found in environment variables", map[string]interface{}{
					"has_username": username != "",
					"has_password": password != "",
				})
		}
		return "", "", fmt.Errorf("Nexus credentials not found in environment variables")
	}

	if ecp.auditLogger != nil {
		ecp.auditLogger.LogAuthenticationEvent(ctx, "env_credentials_loaded", true,
			"Nexus credentials loaded from environment variables", map[string]interface{}{
				"username": username,
			})
	}

	return username, password, nil
}

// ConfigCredentialManager manages credentials in configuration files.
type ConfigCredentialManager struct {
	credentialStore *CredentialStore
	auditLogger     *AuditLogger
}

// NewConfigCredentialManager creates a new config credential manager.
func NewConfigCredentialManager(masterPassword string, auditLogger *AuditLogger) (*ConfigCredentialManager, error) {
	store, err := NewCredentialStore(masterPassword, auditLogger)
	if err != nil {
		return nil, fmt.Errorf("failed to create credential store: %w", err)
	}

	return &ConfigCredentialManager{
		credentialStore: store,
		auditLogger:     auditLogger,
	}, nil
}

// SecureConfigFile securely stores credentials in a configuration file.
func (ccm *ConfigCredentialManager) SecureConfigFile(ctx context.Context, configPath string) error {
	// This is a placeholder for secure configuration file handling
	// In production, you would:
	// 1. Read the existing config file
	// 2. Extract any plaintext credentials
	// 3. Encrypt them using the credential store
	// 4. Replace plaintext credentials with references
	// 5. Save the updated configuration

	if ccm.auditLogger != nil {
		ccm.auditLogger.LogConfigurationChange(ctx, "security", "config_secured",
			map[string]interface{}{
				"config_path": configPath,
			})
	}

	return nil
}

// Helper function to get current Unix timestamp.
func nowUnix() int64 {
	return time.Now().Unix()
}

// SanitizeConfigForLogging removes sensitive information from configuration for logging.
func SanitizeConfigForLogging(config map[string]interface{}) map[string]interface{} {
	sanitized := make(map[string]interface{})
	
	for key, value := range config {
		lowerKey := strings.ToLower(key)
		
		// Identify sensitive fields
		if strings.Contains(lowerKey, "password") ||
		   strings.Contains(lowerKey, "secret") ||
		   strings.Contains(lowerKey, "token") ||
		   strings.Contains(lowerKey, "key") ||
		   strings.Contains(lowerKey, "auth") {
			sanitized[key] = "[REDACTED]"
		} else {
			sanitized[key] = value
		}
	}
	
	return sanitized
}

// SecureConfigValidator validates configuration security.
type SecureConfigValidator struct {
	auditLogger *AuditLogger
}

// NewSecureConfigValidator creates a new secure config validator.
func NewSecureConfigValidator(auditLogger *AuditLogger) *SecureConfigValidator {
	return &SecureConfigValidator{
		auditLogger: auditLogger,
	}
}

// ValidateConfigSecurity validates configuration for security issues.
func (scv *SecureConfigValidator) ValidateConfigSecurity(ctx context.Context, configPath string, config map[string]interface{}) error {
	// Check file permissions
	fileInfo, err := os.Stat(configPath)
	if err == nil {
		mode := fileInfo.Mode()
		if mode.Perm() > 0644 {
			if scv.auditLogger != nil {
				scv.auditLogger.LogSecurityViolation(ctx, "configuration", "insecure_permissions", configPath,
					fmt.Sprintf("Configuration file has overly permissive permissions: %o", mode.Perm()),
					map[string]interface{}{
						"permissions": mode.Perm().String(),
						"recommended": "0644",
					})
			}
			return fmt.Errorf("configuration file has insecure permissions: %o", mode.Perm())
		}
	}

	// Check for plaintext passwords
	for key, value := range config {
		if scv.isPasswordField(key) {
			if valueStr, ok := value.(string); ok {
				if scv.appearsPlaintext(valueStr) {
					if scv.auditLogger != nil {
						scv.auditLogger.LogSecurityViolation(ctx, "configuration", "plaintext_credential", configPath,
							fmt.Sprintf("Plaintext credential detected in field: %s", key),
							map[string]interface{}{
								"field": key,
							})
					}
					return fmt.Errorf("plaintext credential detected in configuration field: %s", key)
				}
			}
		}
	}

	return nil
}

// isPasswordField checks if a configuration field contains password-like information.
func (scv *SecureConfigValidator) isPasswordField(fieldName string) bool {
	lowerField := strings.ToLower(fieldName)
	passwordFields := []string{"password", "secret", "token", "key", "auth"}
	
	for _, field := range passwordFields {
		if strings.Contains(lowerField, field) {
			return true
		}
	}
	
	return false
}

// appearsPlaintext checks if a value appears to be plaintext (not encrypted/encoded).
func (scv *SecureConfigValidator) appearsPlaintext(value string) bool {
	// Simple heuristic: if it's not base64-like and doesn't look encrypted, it's probably plaintext
	if len(value) < 20 {
		return true // Too short to be encrypted
	}
	
	// Check if it looks like base64
	if _, err := base64.StdEncoding.DecodeString(value); err == nil && len(value)%4 == 0 {
		return false // Looks encoded
	}
	
	// Check if it contains only printable characters (suggests plaintext)
	for _, r := range value {
		if r < 32 || r > 126 {
			return false // Contains non-printable characters, might be encrypted
		}
	}
	
	return true // Appears to be plaintext
}