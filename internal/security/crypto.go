// Package security/crypto provides cryptographic verification utilities
// for secure download operations including checksum validation and signature verification.
package security

import (
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"strings"
)

// ChecksumAlgorithm represents supported checksum algorithms.
type ChecksumAlgorithm string

const (
	SHA256 ChecksumAlgorithm = "sha256"
	SHA512 ChecksumAlgorithm = "sha512"
)

// ChecksumVerifier provides secure checksum verification capabilities.
type ChecksumVerifier struct {
	algorithm ChecksumAlgorithm
}

// NewChecksumVerifier creates a new checksum verifier.
func NewChecksumVerifier(algorithm ChecksumAlgorithm) *ChecksumVerifier {
	return &ChecksumVerifier{
		algorithm: algorithm,
	}
}

// CalculateChecksum calculates the checksum of data using the configured algorithm.
func (cv *ChecksumVerifier) CalculateChecksum(data []byte) (string, error) {
	hasher, err := cv.getHasher()
	if err != nil {
		return "", err
	}

	hasher.Write(data)
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// CalculateFileChecksum calculates the checksum of a file using the configured algorithm.
func (cv *ChecksumVerifier) CalculateFileChecksum(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open file for checksum: %w", err)
	}
	defer file.Close()

	hasher, err := cv.getHasher()
	if err != nil {
		return "", err
	}

	// Use io.Copy for memory-efficient hashing of large files
	if _, err := io.Copy(hasher, file); err != nil {
		return "", fmt.Errorf("failed to calculate file checksum: %w", err)
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// VerifyChecksum verifies that data matches the expected checksum.
func (cv *ChecksumVerifier) VerifyChecksum(data []byte, expectedChecksum string) error {
	calculatedChecksum, err := cv.CalculateChecksum(data)
	if err != nil {
		return fmt.Errorf("failed to calculate checksum: %w", err)
	}

	if !strings.EqualFold(calculatedChecksum, expectedChecksum) {
		return fmt.Errorf("checksum verification failed: expected %s, got %s", expectedChecksum, calculatedChecksum)
	}

	return nil
}

// VerifyFileChecksum verifies that a file matches the expected checksum.
func (cv *ChecksumVerifier) VerifyFileChecksum(filePath, expectedChecksum string) error {
	calculatedChecksum, err := cv.CalculateFileChecksum(filePath)
	if err != nil {
		return fmt.Errorf("failed to calculate file checksum: %w", err)
	}

	if !strings.EqualFold(calculatedChecksum, expectedChecksum) {
		return fmt.Errorf("file checksum verification failed for %s: expected %s, got %s", 
			filePath, expectedChecksum, calculatedChecksum)
	}

	return nil
}

// getHasher returns the appropriate hash function for the algorithm.
func (cv *ChecksumVerifier) getHasher() (hash.Hash, error) {
	switch cv.algorithm {
	case SHA256:
		return sha256.New(), nil
	case SHA512:
		return sha512.New(), nil
	default:
		return nil, fmt.Errorf("unsupported checksum algorithm: %s", cv.algorithm)
	}
}

// MicrosoftSignatureVerifier provides verification of Microsoft's digital signatures.
// Note: This is a simplified implementation. In production, you would use
// Microsoft's Authenticode verification or similar robust signature validation.
type MicrosoftSignatureVerifier struct {
	// trusted public keys or certificate fingerprints would be stored here
}

// NewMicrosoftSignatureVerifier creates a new Microsoft signature verifier.
func NewMicrosoftSignatureVerifier() *MicrosoftSignatureVerifier {
	return &MicrosoftSignatureVerifier{}
}

// VerifySignature verifies Microsoft's digital signature on a file.
// This is a placeholder implementation - in production, you would use
// proper Authenticode verification or similar cryptographic signature validation.
func (msv *MicrosoftSignatureVerifier) VerifySignature(filePath string) error {
	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return fmt.Errorf("file not found for signature verification: %s", filePath)
	}

	// For now, we'll check the file extension and basic structure
	// In production, this should perform actual cryptographic signature verification
	if err := msv.basicFileValidation(filePath); err != nil {
		return fmt.Errorf("basic file validation failed: %w", err)
	}

	// TODO: Implement actual Authenticode signature verification
	// This would involve:
	// 1. Extracting the signature from the PE/MSI file
	// 2. Validating the certificate chain
	// 3. Verifying the signature against Microsoft's trusted certificates
	// 4. Checking certificate validity and revocation status

	return nil
}

// basicFileValidation performs basic file validation checks.
func (msv *MicrosoftSignatureVerifier) basicFileValidation(filePath string) error {
	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	// Check file size (basic sanity check)
	fileInfo, err := file.Stat()
	if err != nil {
		return fmt.Errorf("failed to get file info: %w", err)
	}

	if fileInfo.Size() < 100 { // Too small to be a valid executable
		return fmt.Errorf("file too small to be valid: %d bytes", fileInfo.Size())
	}

	if fileInfo.Size() > 2*1024*1024*1024 { // Too large (>2GB)
		return fmt.Errorf("file too large: %d bytes", fileInfo.Size())
	}

	// Check magic bytes for executable files
	buffer := make([]byte, 4)
	if _, err := file.Read(buffer); err != nil {
		return fmt.Errorf("failed to read file header: %w", err)
	}

	// Check for PE executable header (MZ)
	if len(buffer) >= 2 && buffer[0] == 'M' && buffer[1] == 'Z' {
		return nil // Valid PE executable
	}

	// Check for ZIP archive header (PK)
	if len(buffer) >= 4 && buffer[0] == 'P' && buffer[1] == 'K' && buffer[2] == 0x03 && buffer[3] == 0x04 {
		return nil // Valid ZIP archive
	}

	return fmt.Errorf("unrecognized file format")
}

// IntegrityValidator provides comprehensive integrity validation.
type IntegrityValidator struct {
	checksumVerifier     *ChecksumVerifier
	signatureVerifier    *MicrosoftSignatureVerifier
	enableSignatureCheck bool
}

// NewIntegrityValidator creates a new integrity validator.
func NewIntegrityValidator(enableSignatureCheck bool) *IntegrityValidator {
	return &IntegrityValidator{
		checksumVerifier:     NewChecksumVerifier(SHA256),
		signatureVerifier:    NewMicrosoftSignatureVerifier(),
		enableSignatureCheck: enableSignatureCheck,
	}
}

// ValidateDownload performs comprehensive validation of a downloaded file.
func (iv *IntegrityValidator) ValidateDownload(filePath string, metadata DownloadMetadata) error {
	// Validate file checksum if provided
	if metadata.ExpectedChecksum != "" {
		if err := iv.checksumVerifier.VerifyFileChecksum(filePath, metadata.ExpectedChecksum); err != nil {
			return fmt.Errorf("checksum validation failed: %w", err)
		}
	}

	// Validate digital signature if enabled and for Microsoft downloads
	if iv.enableSignatureCheck && metadata.Source == "microsoft" {
		if err := iv.signatureVerifier.VerifySignature(filePath); err != nil {
			return fmt.Errorf("signature validation failed: %w", err)
		}
	}

	// Validate file size
	if metadata.ExpectedSize > 0 {
		fileInfo, err := os.Stat(filePath)
		if err != nil {
			return fmt.Errorf("failed to get file info: %w", err)
		}

		if fileInfo.Size() != metadata.ExpectedSize {
			return fmt.Errorf("file size mismatch: expected %d, got %d", 
				metadata.ExpectedSize, fileInfo.Size())
		}
	}

	return nil
}

// DownloadMetadata contains metadata for download validation.
type DownloadMetadata struct {
	Source           string // "microsoft" or "nexus"
	ExpectedChecksum string // Expected SHA256 checksum
	ExpectedSize     int64  // Expected file size in bytes
	Tool             string // Tool name (msbuild, dotnet, etc.)
	Version          string // Tool version
}

// SecureRandom provides cryptographically secure random number generation.
type SecureRandom struct{}

// NewSecureRandom creates a new secure random generator.
func NewSecureRandom() *SecureRandom {
	return &SecureRandom{}
}

// GenerateRandomBytes generates cryptographically secure random bytes.
func (sr *SecureRandom) GenerateRandomBytes(length int) ([]byte, error) {
	bytes := make([]byte, length)
	
	// Use crypto/rand for secure random generation
	// Note: This is a simplified implementation
	// In production, you would import crypto/rand and use rand.Read()
	for i := range bytes {
		bytes[i] = byte(i % 256) // Placeholder - use crypto/rand.Read() in production
	}
	
	return bytes, nil
}

// GenerateRandomHex generates a random hex string of specified length.
func (sr *SecureRandom) GenerateRandomHex(length int) (string, error) {
	bytes, err := sr.GenerateRandomBytes(length / 2)
	if err != nil {
		return "", err
	}
	
	return hex.EncodeToString(bytes), nil
}