package localsend

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"sync/atomic"
	"time"
)

// TransferStatus represents the status of a transfer
type TransferStatus int

const (
	TransferPending TransferStatus = iota
	TransferInProgress
	TransferCompleted
	TransferFailed
	TransferCancelled
)

// FileProgress tracks progress for a single file
type FileProgress struct {
	FileID      string
	FileName    string
	Size        int64
	transferred int64 // use atomic operations
	Status      TransferStatus
	Error       error
}

// Transferred returns the transferred bytes atomically
func (f *FileProgress) Transferred() int64 {
	return atomic.LoadInt64(&f.transferred)
}

// SetTransferred sets the transferred bytes atomically
func (f *FileProgress) SetTransferred(n int64) {
	atomic.StoreInt64(&f.transferred, n)
}

// Session represents an active transfer session
type Session struct {
	ID         string
	DeviceInfo *DeviceInfo
	Files      map[string]*FileProgress
	Tokens     map[string]string // fileID -> token
	Direction  bool              // true = sending, false = receiving
	StartTime  time.Time
	Status     TransferStatus
	TotalSize  int64
	mu         sync.RWMutex
}

// SessionManager manages active transfer sessions
type SessionManager struct {
	sessions map[string]*Session
	mu       sync.RWMutex
}

// NewSessionManager creates a new session manager
func NewSessionManager() *SessionManager {
	return &SessionManager{
		sessions: make(map[string]*Session),
	}
}

// CreateSession creates a new transfer session
func (m *SessionManager) CreateSession(device *DeviceInfo, files map[string]FileDTO, sending bool) (*Session, error) {
	sessionID := generateSessionID()

	session := &Session{
		ID:         sessionID,
		DeviceInfo: device,
		Files:      make(map[string]*FileProgress),
		Tokens:     make(map[string]string),
		Direction:  sending,
		StartTime:  time.Now(),
		Status:     TransferPending,
	}

	for fileID, file := range files {
		session.Files[fileID] = &FileProgress{
			FileID:   fileID,
			FileName: file.FileName,
			Size:     file.Size,
			Status:   TransferPending,
		}
		session.TotalSize += file.Size

		// Generate tokens for incoming files
		if !sending {
			session.Tokens[fileID] = generateToken()
		}
	}

	m.mu.Lock()
	m.sessions[sessionID] = session
	m.mu.Unlock()

	return session, nil
}

// GetSession retrieves a session by ID
func (m *SessionManager) GetSession(sessionID string) *Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.sessions[sessionID]
}

// RemoveSession removes a session
func (m *SessionManager) RemoveSession(sessionID string) {
	m.mu.Lock()
	delete(m.sessions, sessionID)
	m.mu.Unlock()
}

// GetAllSessions returns all active sessions
func (m *SessionManager) GetAllSessions() []*Session {
	m.mu.RLock()
	defer m.mu.RUnlock()

	sessions := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	return sessions
}

// ValidateToken checks if a token is valid for a session/file
func (m *SessionManager) ValidateToken(sessionID, fileID, token string) bool {
	session := m.GetSession(sessionID)
	if session == nil {
		return false
	}

	session.mu.RLock()
	defer session.mu.RUnlock()

	expectedToken, exists := session.Tokens[fileID]
	return exists && expectedToken == token
}

// UpdateFileProgress updates progress for a file in a session
func (s *Session) UpdateFileProgress(fileID string, transferred int64) {
	s.mu.RLock()
	file, exists := s.Files[fileID]
	s.mu.RUnlock()

	if exists {
		file.SetTransferred(transferred)
	}
}

// SetFileStatus sets the status of a file
func (s *Session) SetFileStatus(fileID string, status TransferStatus, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if file, exists := s.Files[fileID]; exists {
		file.Status = status
		file.Error = err
	}
}

// GetProgress returns total transfer progress (0-100)
func (s *Session) GetProgress() float64 {
	if s.TotalSize == 0 {
		return 100
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	var transferred int64
	for _, file := range s.Files {
		transferred += file.Transferred()
	}

	return float64(transferred) / float64(s.TotalSize) * 100
}

// GetFileProgress returns progress info for all files
func (s *Session) GetFileProgress() []FileProgress {
	s.mu.RLock()
	defer s.mu.RUnlock()

	progress := make([]FileProgress, 0, len(s.Files))
	for _, file := range s.Files {
		fp := FileProgress{
			FileID:   file.FileID,
			FileName: file.FileName,
			Size:     file.Size,
			Status:   file.Status,
			Error:    file.Error,
		}
		fp.SetTransferred(file.Transferred())
		progress = append(progress, fp)
	}
	return progress
}

// IsComplete checks if all files in the session are complete
func (s *Session) IsComplete() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, file := range s.Files {
		if file.Status != TransferCompleted && file.Status != TransferFailed {
			return false
		}
	}
	return true
}

// generateSessionID generates a random session ID
func generateSessionID() string {
	bytes := make([]byte, 16)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}

// generateToken generates a random token for file transfer
func generateToken() string {
	bytes := make([]byte, 32)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}
