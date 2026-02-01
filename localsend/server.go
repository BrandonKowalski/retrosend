package localsend

import (
	"context"
	"fmt"
	"log"
	"net/http"

	"retrosend/internal"
)

// Server is the LocalSend HTTPS server
type Server struct {
	deviceInfo *DeviceInfo
	config     *internal.Config
	discovery  *Discovery
	sessions   *SessionManager
	tlsManager *TLSManager
	httpServer *http.Server
	handlers   *Handlers

	// Callbacks for UI integration
	OnIncomingRequest   func(ctx context.Context, req *PrepareUploadRequest) bool
	OnSessionCreated    func(*Session) // Called after session is created for incoming transfer
	OnTransferComplete  func(*Session)
	OnTransferCancelled func(*Session)
	OnTransferProgress  func(*Session)
	GetDownloadDir      func() string // Returns current download directory (may be customized per-transfer)
}

// NewServer creates a new LocalSend server
func NewServer(config *internal.Config, sessions *SessionManager) *Server {
	return &Server{
		config:   config,
		sessions: sessions,
	}
}

// Initialize sets up the server with TLS and device info
func (s *Server) Initialize() error {
	// Initialize TLS
	s.tlsManager = NewTLSManager()
	if err := s.tlsManager.LoadOrGenerate(); err != nil {
		return fmt.Errorf("failed to initialize TLS: %w", err)
	}

	// Create device info
	s.deviceInfo = &DeviceInfo{
		Alias:       s.config.DeviceAlias,
		Version:     ProtocolVersion,
		DeviceModel: internal.GetDeviceModel(),
		DeviceType:  DeviceTypeHeadless,
		Fingerprint: s.tlsManager.GetFingerprint(),
		Port:        DefaultPort,
		Protocol:    "https",
		Download:    true,
	}

	return nil
}

// SetDiscovery sets the discovery service reference
func (s *Server) SetDiscovery(discovery *Discovery) {
	s.discovery = discovery
}

// GetDeviceInfo returns the server's device info
func (s *Server) GetDeviceInfo() *DeviceInfo {
	return s.deviceInfo
}

// GetFingerprint returns the TLS certificate fingerprint
func (s *Server) GetFingerprint() string {
	return s.tlsManager.GetFingerprint()
}

// Start starts the HTTPS server
func (s *Server) Start() error {
	log.Printf("[Server] Starting HTTPS server on port %d", DefaultPort)
	log.Printf("[Server] Device alias: %s", s.deviceInfo.Alias)
	log.Printf("[Server] Fingerprint: %s", s.deviceInfo.Fingerprint)

	s.handlers = NewHandlers(s)

	mux := http.NewServeMux()

	// Register endpoints
	mux.HandleFunc("/api/localsend/v2/info", s.handlers.HandleInfo)
	mux.HandleFunc("/api/localsend/v2/register", s.handlers.HandleRegister)
	mux.HandleFunc("/api/localsend/v2/prepare-upload", s.handlers.HandlePrepareUpload)
	mux.HandleFunc("/api/localsend/v2/upload", s.handlers.HandleUpload)
	mux.HandleFunc("/api/localsend/v2/cancel", s.handlers.HandleCancel)
	mux.HandleFunc("/api/localsend/v2/prepare-download", s.handlers.HandlePrepareDownload)
	mux.HandleFunc("/api/localsend/v2/download", s.handlers.HandleDownload)

	log.Printf("[Server] Registered endpoints: info, register, prepare-upload, upload, cancel, prepare-download, download")

	s.httpServer = &http.Server{
		Addr:      fmt.Sprintf(":%d", DefaultPort),
		Handler:   mux,
		TLSConfig: s.tlsManager.GetTLSConfig(),
	}

	// Start server in goroutine
	go func() {
		log.Printf("[Server] HTTPS server listening on :%d", DefaultPort)
		err := s.httpServer.ListenAndServeTLS("", "")
		if err != nil && err != http.ErrServerClosed {
			log.Printf("[Server] Server error: %v", err)
		}
	}()

	return nil
}

// Stop stops the HTTPS server
func (s *Server) Stop() error {
	if s.httpServer != nil {
		return s.httpServer.Shutdown(context.Background())
	}
	return nil
}

// GetSessions returns the session manager
func (s *Server) GetSessions() *SessionManager {
	return s.sessions
}

// UpdateDeviceAlias updates the device alias
func (s *Server) UpdateDeviceAlias(alias string) {
	s.deviceInfo.Alias = alias
	s.config.DeviceAlias = alias
}
