package localsend

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// TLSManager handles certificate generation and loading
type TLSManager struct {
	certPath    string
	keyPath     string
	certificate *tls.Certificate
	fingerprint string
}

// NewTLSManager creates a new TLS manager
func NewTLSManager() *TLSManager {
	return &TLSManager{
		certPath: filepath.Join("certs", "cert.pem"),
		keyPath:  filepath.Join("certs", "key.pem"),
	}
}

// LoadOrGenerate loads existing certificates or generates new ones
func (m *TLSManager) LoadOrGenerate() error {
	// Try to load existing certificate
	if m.loadExisting() {
		return nil
	}

	// Generate new certificate
	return m.generate()
}

// loadExisting attempts to load existing certificate files
func (m *TLSManager) loadExisting() bool {
	cert, err := tls.LoadX509KeyPair(m.certPath, m.keyPath)
	if err != nil {
		return false
	}

	m.certificate = &cert

	// Calculate fingerprint
	if len(cert.Certificate) > 0 {
		hash := sha256.Sum256(cert.Certificate[0])
		m.fingerprint = formatFingerprint(hash[:])
	}

	return true
}

// generate creates a new self-signed certificate
func (m *TLSManager) generate() error {
	// Generate ECDSA P-256 key
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("failed to generate private key: %w", err)
	}

	// Create certificate template
	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return fmt.Errorf("failed to generate serial number: %w", err)
	}

	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Organization: []string{"LocalSend"},
			CommonName:   "LocalSend Device",
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().AddDate(10, 0, 0), // Valid for 10 years
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IPAddresses:           nil, // Will accept any IP
	}

	// Create certificate
	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, &privateKey.PublicKey, privateKey)
	if err != nil {
		return fmt.Errorf("failed to create certificate: %w", err)
	}

	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(m.certPath), 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	// Write certificate
	certFile, err := os.Create(m.certPath)
	if err != nil {
		return fmt.Errorf("failed to create cert file: %w", err)
	}
	defer certFile.Close()

	if err := pem.Encode(certFile, &pem.Block{Type: "CERTIFICATE", Bytes: certDER}); err != nil {
		return fmt.Errorf("failed to write certificate: %w", err)
	}

	// Write private key
	keyFile, err := os.Create(m.keyPath)
	if err != nil {
		return fmt.Errorf("failed to create key file: %w", err)
	}
	defer keyFile.Close()

	keyDER, err := x509.MarshalECPrivateKey(privateKey)
	if err != nil {
		return fmt.Errorf("failed to marshal private key: %w", err)
	}

	if err := pem.Encode(keyFile, &pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}); err != nil {
		return fmt.Errorf("failed to write private key: %w", err)
	}

	// Set restrictive permissions on key file
	if err := os.Chmod(m.keyPath, 0600); err != nil {
		return fmt.Errorf("failed to set key permissions: %w", err)
	}

	// Load the newly created certificate
	cert, err := tls.LoadX509KeyPair(m.certPath, m.keyPath)
	if err != nil {
		return fmt.Errorf("failed to load generated certificate: %w", err)
	}

	m.certificate = &cert

	// Calculate fingerprint
	hash := sha256.Sum256(certDER)
	m.fingerprint = formatFingerprint(hash[:])

	return nil
}

// GetCertificate returns the TLS certificate
func (m *TLSManager) GetCertificate() *tls.Certificate {
	return m.certificate
}

// GetFingerprint returns the certificate fingerprint
func (m *TLSManager) GetFingerprint() string {
	return m.fingerprint
}

// GetTLSConfig returns a TLS config for the server
func (m *TLSManager) GetTLSConfig() *tls.Config {
	return &tls.Config{
		Certificates: []tls.Certificate{*m.certificate},
		MinVersion:   tls.VersionTLS12,
	}
}

// GetClientTLSConfig returns a TLS config for the client (skip verification for self-signed certs)
func GetClientTLSConfig() *tls.Config {
	return &tls.Config{
		InsecureSkipVerify: true, // LocalSend uses self-signed certs
	}
}

// formatFingerprint formats a hash as a fingerprint string
// Note: LocalSend uses uppercase hex without prefix
func formatFingerprint(hash []byte) string {
	return strings.ToUpper(hex.EncodeToString(hash))
}

// CertPath returns the certificate file path
func (m *TLSManager) CertPath() string {
	return m.certPath
}

// KeyPath returns the key file path
func (m *TLSManager) KeyPath() string {
	return m.keyPath
}
