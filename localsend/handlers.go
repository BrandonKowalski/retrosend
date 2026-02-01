package localsend

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Handlers contains all HTTP endpoint handlers
type Handlers struct {
	server *Server
}

// NewHandlers creates a new Handlers instance
func NewHandlers(server *Server) *Handlers {
	return &Handlers{server: server}
}

// HandleInfo handles GET /api/localsend/v2/info
func (h *Handlers) HandleInfo(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Handler] GET /info from %s", r.RemoteAddr)

	if r.Method != http.MethodGet {
		log.Printf("[Handler] Method not allowed: %s", r.Method)
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(h.server.deviceInfo)
	log.Printf("[Handler] Responded with device info")
}

// HandleRegister handles POST /api/localsend/v2/register
func (h *Handlers) HandleRegister(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Handler] POST /register from %s", r.RemoteAddr)

	if r.Method != http.MethodPost {
		log.Printf("[Handler] Method not allowed: %s", r.Method)
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("[Handler] Failed to decode register request: %v", err)
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	log.Printf("[Handler] Register request from: %s (fingerprint: %s)", req.Alias, req.Fingerprint)

	// Convert to DeviceInfo
	info := &DeviceInfo{
		Alias:       req.Alias,
		Version:     req.Version,
		DeviceModel: req.DeviceModel,
		DeviceType:  req.DeviceType,
		Fingerprint: req.Fingerprint,
		Port:        req.Port,
		Protocol:    req.Protocol,
		Download:    req.Download,
		IP:          strings.Split(r.RemoteAddr, ":")[0],
	}

	// Add to discovery
	if h.server.discovery != nil {
		h.server.discovery.AddDeviceFromHTTP(info)
		log.Printf("[Handler] Added device via HTTP: %s @ %s", info.Alias, info.IP)
	}

	// Respond with our device info
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(h.server.deviceInfo)
}

// HandlePrepareUpload handles POST /api/localsend/v2/prepare-upload
func (h *Handlers) HandlePrepareUpload(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Handler] POST /prepare-upload from %s", r.RemoteAddr)

	if r.Method != http.MethodPost {
		log.Printf("[Handler] Method not allowed: %s", r.Method)
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Read and log the raw body for debugging
	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		log.Printf("[Handler] Failed to read request body: %v", err)
		http.Error(w, "Failed to read body", http.StatusBadRequest)
		return
	}
	log.Printf("[Handler] Raw prepare-upload body: %s", string(bodyBytes))

	var req PrepareUploadRequest
	if err := json.Unmarshal(bodyBytes, &req); err != nil {
		log.Printf("[Handler] Failed to decode prepare-upload request: %v", err)
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	log.Printf("[Handler] Prepare-upload from: %s, %d files", req.Info.Alias, len(req.Files))
	for fileID, f := range req.Files {
		log.Printf("[Handler]   File: %s (%s, %d bytes)", f.FileName, fileID, f.Size)
	}

	// Set IP from remote address
	req.Info.IP = strings.Split(r.RemoteAddr, ":")[0]

	// Notify UI of incoming request
	if h.server.OnIncomingRequest != nil {
		log.Printf("[Handler] Waiting for user to accept/decline...")
		accepted := h.server.OnIncomingRequest(r.Context(), &req)
		if !accepted {
			log.Printf("[Handler] User declined transfer or sender disconnected")
			http.Error(w, "Transfer declined", http.StatusForbidden)
			return
		}
		log.Printf("[Handler] User accepted transfer")
	}

	// Create session
	session, err := h.server.sessions.CreateSession(&req.Info, req.Files, false)
	if err != nil {
		log.Printf("[Handler] Failed to create session: %v", err)
		http.Error(w, "Failed to create session", http.StatusInternalServerError)
		return
	}

	log.Printf("[Handler] Created session: %s", session.ID)

	// Notify UI that session is ready
	if h.server.OnSessionCreated != nil {
		h.server.OnSessionCreated(session)
	}

	// Build response with file tokens
	resp := PrepareUploadResponse{
		SessionID: session.ID,
		Files:     session.Tokens,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// HandleUpload handles POST /api/localsend/v2/upload
func (h *Handlers) HandleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get query parameters
	sessionID := r.URL.Query().Get("sessionId")
	fileID := r.URL.Query().Get("fileId")
	token := r.URL.Query().Get("token")

	if sessionID == "" || fileID == "" || token == "" {
		http.Error(w, "Missing required parameters", http.StatusBadRequest)
		return
	}

	// Validate token
	if !h.server.sessions.ValidateToken(sessionID, fileID, token) {
		http.Error(w, "Invalid token", http.StatusForbidden)
		return
	}

	// Get session
	session := h.server.sessions.GetSession(sessionID)
	if session == nil {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}

	// Get file info
	session.mu.RLock()
	fileProgress, exists := session.Files[fileID]
	session.mu.RUnlock()

	if !exists {
		http.Error(w, "File not found in session", http.StatusNotFound)
		return
	}

	// Get download directory (may be customized for this transfer)
	downloadDir := h.server.config.StartDirectory
	if h.server.GetDownloadDir != nil {
		downloadDir = h.server.GetDownloadDir()
	}

	// Create download directory if needed
	if err := os.MkdirAll(downloadDir, 0755); err != nil {
		http.Error(w, "Failed to create download directory", http.StatusInternalServerError)
		return
	}

	// Create destination file
	destPath := filepath.Join(downloadDir, fileProgress.FileName)
	destPath = h.uniqueFilePath(destPath)

	file, err := os.Create(destPath)
	if err != nil {
		http.Error(w, "Failed to create file", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	// Update status
	session.SetFileStatus(fileID, TransferInProgress, nil)
	session.Status = TransferInProgress

	// Copy data with progress tracking
	var written int64
	buf := make([]byte, 32*1024)
	for {
		n, err := r.Body.Read(buf)
		if n > 0 {
			_, writeErr := file.Write(buf[:n])
			if writeErr != nil {
				session.SetFileStatus(fileID, TransferFailed, writeErr)
				http.Error(w, "Failed to write file", http.StatusInternalServerError)
				return
			}
			written += int64(n)
			session.UpdateFileProgress(fileID, written)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			session.SetFileStatus(fileID, TransferFailed, err)
			http.Error(w, "Failed to read request body", http.StatusInternalServerError)
			return
		}
	}

	// Mark file as complete
	session.SetFileStatus(fileID, TransferCompleted, nil)

	// Check if all files are complete
	if session.IsComplete() {
		session.Status = TransferCompleted
		if h.server.OnTransferComplete != nil {
			h.server.OnTransferComplete(session)
		}
	}

	w.WriteHeader(http.StatusOK)
}

// HandleCancel handles POST /api/localsend/v2/cancel
func (h *Handlers) HandleCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sessionID := r.URL.Query().Get("sessionId")
	if sessionID == "" {
		var req CancelRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
			sessionID = req.SessionID
		}
	}

	if sessionID == "" {
		http.Error(w, "Missing session ID", http.StatusBadRequest)
		return
	}

	session := h.server.sessions.GetSession(sessionID)
	if session != nil {
		session.Status = TransferCancelled
		if h.server.OnTransferCancelled != nil {
			h.server.OnTransferCancelled(session)
		}
	}

	w.WriteHeader(http.StatusOK)
}

// HandlePrepareDownload handles POST /api/localsend/v2/prepare-download
func (h *Handlers) HandlePrepareDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req PrepareDownloadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Get session if specified
	var session *Session
	if req.SessionID != "" {
		session = h.server.sessions.GetSession(req.SessionID)
	}

	if session == nil {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}

	// Build file list from session
	files := make(map[string]FileDTO)
	session.mu.RLock()
	for fileID, progress := range session.Files {
		files[fileID] = FileDTO{
			ID:       fileID,
			FileName: progress.FileName,
			Size:     progress.Size,
			FileType: DetectFileType(progress.FileName),
		}
	}
	session.mu.RUnlock()

	resp := PrepareDownloadResponse{
		SessionID: session.ID,
		Files:     files,
		Info:      *h.server.deviceInfo,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// HandleDownload handles GET /api/localsend/v2/download
func (h *Handlers) HandleDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sessionID := r.URL.Query().Get("sessionId")
	fileID := r.URL.Query().Get("fileId")

	if sessionID == "" || fileID == "" {
		http.Error(w, "Missing required parameters", http.StatusBadRequest)
		return
	}

	session := h.server.sessions.GetSession(sessionID)
	if session == nil {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}

	// Get file path from session metadata
	session.mu.RLock()
	fileProgress, exists := session.Files[fileID]
	session.mu.RUnlock()

	if !exists {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}

	// The file path should be stored when preparing to send
	// For now, we'll construct it from the download directory
	filePath := filepath.Join(h.server.config.StartDirectory, fileProgress.FileName)

	file, err := os.Open(filePath)
	if err != nil {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}
	defer file.Close()

	// Update status
	session.SetFileStatus(fileID, TransferInProgress, nil)

	// Set content type
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", fileProgress.FileName))

	// Stream file
	var written int64
	buf := make([]byte, 32*1024)
	for {
		n, err := file.Read(buf)
		if n > 0 {
			_, writeErr := w.Write(buf[:n])
			if writeErr != nil {
				session.SetFileStatus(fileID, TransferFailed, writeErr)
				return
			}
			written += int64(n)
			session.UpdateFileProgress(fileID, written)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			session.SetFileStatus(fileID, TransferFailed, err)
			return
		}
	}

	session.SetFileStatus(fileID, TransferCompleted, nil)

	if session.IsComplete() {
		session.Status = TransferCompleted
		if h.server.OnTransferComplete != nil {
			h.server.OnTransferComplete(session)
		}
	}
}

// uniqueFilePath returns a unique file path by appending a number if needed
func (h *Handlers) uniqueFilePath(path string) string {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return path
	}

	dir := filepath.Dir(path)
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(filepath.Base(path), ext)

	for i := 1; ; i++ {
		newPath := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
		if _, err := os.Stat(newPath); os.IsNotExist(err) {
			return newPath
		}
	}
}
