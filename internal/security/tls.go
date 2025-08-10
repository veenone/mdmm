// Package security/tls provides secure TLS configuration and certificate validation
// for HTTPS connections in download operations.
package security

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"time"
)

// TLSConfig holds TLS security configuration.
type TLSConfig struct {
	MinVersion               uint16
	MaxVersion               uint16
	CipherSuites            []uint16
	CurvePreferences        []tls.CurveID
	PreferServerCipherSuites bool
	InsecureSkipVerify      bool
	EnableCertificatePinning bool
}

// SecureTLSConfigBuilder builds secure TLS configurations.
type SecureTLSConfigBuilder struct {
	config           *TLSConfig
	certValidator    *CertificateValidator
	customCertPool   *x509.CertPool
}

// NewSecureTLSConfigBuilder creates a new secure TLS config builder.
func NewSecureTLSConfigBuilder() *SecureTLSConfigBuilder {
	return &SecureTLSConfigBuilder{
		config: &TLSConfig{
			MinVersion:               tls.VersionTLS12, // Minimum TLS 1.2
			MaxVersion:               tls.VersionTLS13, // Allow TLS 1.3
			PreferServerCipherSuites: false,            // Client preference
			InsecureSkipVerify:      false,            // Always verify certificates
			EnableCertificatePinning: true,            // Enable certificate pinning
		},
		certValidator: NewCertificateValidator(),
		customCertPool: x509.NewCertPool(),
	}
}

// WithMinTLSVersion sets the minimum TLS version.
func (builder *SecureTLSConfigBuilder) WithMinTLSVersion(version uint16) *SecureTLSConfigBuilder {
	if version >= tls.VersionTLS12 {
		builder.config.MinVersion = version
	}
	return builder
}

// WithCertificatePinning enables or disables certificate pinning.
func (builder *SecureTLSConfigBuilder) WithCertificatePinning(enabled bool) *SecureTLSConfigBuilder {
	builder.config.EnableCertificatePinning = enabled
	return builder
}

// Build creates a secure TLS configuration.
func (builder *SecureTLSConfigBuilder) Build() *tls.Config {
	config := &tls.Config{
		MinVersion:               builder.config.MinVersion,
		MaxVersion:               builder.config.MaxVersion,
		CipherSuites:            builder.getSecureCipherSuites(),
		CurvePreferences:        builder.getSecureCurves(),
		PreferServerCipherSuites: builder.config.PreferServerCipherSuites,
		InsecureSkipVerify:      builder.config.InsecureSkipVerify,
		RootCAs:                 builder.customCertPool,
	}

	// Add certificate verification callback if pinning is enabled
	if builder.config.EnableCertificatePinning {
		config.VerifyPeerCertificate = builder.verifyPeerCertificate
	}

	return config
}

// getSecureCipherSuites returns a list of secure cipher suites.
func (builder *SecureTLSConfigBuilder) getSecureCipherSuites() []uint16 {
	return []uint16{
		// TLS 1.3 cipher suites (preferred)
		tls.TLS_AES_256_GCM_SHA384,
		tls.TLS_AES_128_GCM_SHA256,
		tls.TLS_CHACHA20_POLY1305_SHA256,

		// TLS 1.2 cipher suites (fallback)
		tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
		tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
		tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
		tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
		tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305,
		tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305,
	}
}

// getSecureCurves returns a list of secure elliptic curves.
func (builder *SecureTLSConfigBuilder) getSecureCurves() []tls.CurveID {
	return []tls.CurveID{
		tls.X25519,    // Preferred
		tls.CurveP521,
		tls.CurveP384,
		tls.CurveP256,
	}
}

// verifyPeerCertificate performs additional certificate validation including pinning.
func (builder *SecureTLSConfigBuilder) verifyPeerCertificate(rawCerts [][]byte, verifiedChains [][]*x509.Certificate) error {
	if len(rawCerts) == 0 {
		return fmt.Errorf("no certificates provided")
	}

	// Parse certificates
	var certs []*x509.Certificate
	for _, rawCert := range rawCerts {
		cert, err := x509.ParseCertificate(rawCert)
		if err != nil {
			return fmt.Errorf("failed to parse certificate: %w", err)
		}
		certs = append(certs, cert)
	}

	// Get hostname from the first certificate (leaf certificate)
	if len(certs) > 0 {
		hostname := certs[0].Subject.CommonName
		if len(certs[0].DNSNames) > 0 {
			hostname = certs[0].DNSNames[0]
		}

		// Perform certificate pinning validation
		if err := builder.certValidator.ValidateCertificate(hostname, certs); err != nil {
			return fmt.Errorf("certificate pinning validation failed: %w", err)
		}
	}

	// Additional security checks
	if err := builder.performAdditionalCertificateChecks(certs); err != nil {
		return fmt.Errorf("additional certificate validation failed: %w", err)
	}

	return nil
}

// performAdditionalCertificateChecks performs additional security validations on certificates.
func (builder *SecureTLSConfigBuilder) performAdditionalCertificateChecks(certs []*x509.Certificate) error {
	if len(certs) == 0 {
		return fmt.Errorf("no certificates to validate")
	}

	leafCert := certs[0]

	// Check certificate validity period
	now := time.Now()
	if now.Before(leafCert.NotBefore) {
		return fmt.Errorf("certificate is not yet valid (valid from %v)", leafCert.NotBefore)
	}
	if now.After(leafCert.NotAfter) {
		return fmt.Errorf("certificate has expired (expired on %v)", leafCert.NotAfter)
	}

	// Check certificate is not expiring soon (within 30 days)
	thirtyDaysFromNow := now.Add(30 * 24 * time.Hour)
	if thirtyDaysFromNow.After(leafCert.NotAfter) {
		// This is a warning, not an error - log it but don't fail
		// In production, you might want to log this warning
	}

	// Check key usage
	if leafCert.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
		return fmt.Errorf("certificate does not have digital signature key usage")
	}

	// Check extended key usage for server authentication
	hasServerAuth := false
	for _, usage := range leafCert.ExtKeyUsage {
		if usage == x509.ExtKeyUsageServerAuth {
			hasServerAuth = true
			break
		}
	}
	if !hasServerAuth {
		return fmt.Errorf("certificate does not have server authentication extended key usage")
	}

	// Check certificate signature algorithm is secure
	if err := builder.validateSignatureAlgorithm(leafCert.SignatureAlgorithm); err != nil {
		return fmt.Errorf("insecure certificate signature algorithm: %w", err)
	}

	return nil
}

// validateSignatureAlgorithm checks if the certificate signature algorithm is secure.
func (builder *SecureTLSConfigBuilder) validateSignatureAlgorithm(sigAlg x509.SignatureAlgorithm) error {
	// List of insecure signature algorithms
	insecureAlgorithms := []x509.SignatureAlgorithm{
		x509.MD2WithRSA,
		x509.MD5WithRSA,
		x509.SHA1WithRSA,
		x509.DSAWithSHA1,
		x509.ECDSAWithSHA1,
	}

	for _, insecure := range insecureAlgorithms {
		if sigAlg == insecure {
			return fmt.Errorf("signature algorithm %v is not secure", sigAlg)
		}
	}

	return nil
}

// SecureHTTPClient creates an HTTP client with secure TLS configuration.
func NewSecureHTTPClient(timeout time.Duration) *http.Client {
	tlsConfig := NewSecureTLSConfigBuilder().
		WithMinTLSVersion(tls.VersionTLS12).
		WithCertificatePinning(true).
		Build()

	transport := &http.Transport{
		TLSClientConfig:       tlsConfig,
		DisableCompression:   false,
		MaxIdleConns:         20,
		MaxIdleConnsPerHost:  10,
		IdleConnTimeout:      60 * time.Second,
		TLSHandshakeTimeout:  10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}

	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// Limit redirects to prevent redirect loops
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}

			// Validate redirect URL
			validator := NewURLValidator()
			if _, err := validator.ValidateURL(req.URL.String()); err != nil {
				return fmt.Errorf("redirect to unsafe URL blocked: %w", err)
			}

			// Preserve headers on redirects
			for key, val := range via[0].Header {
				req.Header[key] = val
			}

			return nil
		},
	}
}

// HTTPSOnlyTransport wraps an http.RoundTripper to ensure only HTTPS requests.
type HTTPSOnlyTransport struct {
	Transport http.RoundTripper
}

// RoundTrip implements the http.RoundTripper interface with HTTPS enforcement.
func (t *HTTPSOnlyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" {
		return nil, fmt.Errorf("only HTTPS requests are allowed, got: %s", req.URL.Scheme)
	}
	
	return t.Transport.RoundTrip(req)
}

// WrapWithHTTPSOnly wraps an HTTP client to only allow HTTPS requests.
func WrapWithHTTPSOnly(client *http.Client) *http.Client {
	// Create a copy of the client
	httpsClient := *client
	
	// Wrap the transport
	httpsClient.Transport = &HTTPSOnlyTransport{
		Transport: client.Transport,
	}
	
	return &httpsClient
}