package main

import (
	"sync"

	"retrosend/internal"
	"retrosend/localsend"
)

type AppState struct {
	mu                    sync.RWMutex
	Config                *internal.Config
	Discovery             *localsend.Discovery
	Server                *localsend.Server
	Client                *localsend.Client
	Sessions              *localsend.SessionManager
	SelectedFiles         []string
	TargetDevice          *localsend.DeviceInfo
	IncomingRequest       *localsend.PrepareUploadRequest
	ActiveSession         *localsend.Session
	IsSending             bool
	IncomingRequestChan   chan *localsend.PrepareUploadRequest
	IncomingResponseChan  chan bool
	IncomingSessionChan   chan *localsend.Session
	IncomingCancelledChan chan struct{} // Signaled when sender disconnects
	CustomDownloadPath    string        // Set per incoming request, cleared after transfer

	// Always-listening: pending incoming request waiting to be handled
	PendingIncomingRequest *localsend.PrepareUploadRequest
}

var State *AppState

func InitState(cfg *internal.Config) {
	State = &AppState{
		Config:                cfg,
		Sessions:              localsend.NewSessionManager(),
		IncomingRequestChan:   make(chan *localsend.PrepareUploadRequest, 1),
		IncomingResponseChan:  make(chan bool, 1),
		IncomingSessionChan:   make(chan *localsend.Session, 1),
		IncomingCancelledChan: make(chan struct{}, 1),
	}
}

func (s *AppState) SetSelectedFiles(files []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.SelectedFiles = files
}

func (s *AppState) GetSelectedFiles() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.SelectedFiles
}

func (s *AppState) SetTargetDevice(device *localsend.DeviceInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.TargetDevice = device
}

func (s *AppState) GetTargetDevice() *localsend.DeviceInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.TargetDevice
}

func (s *AppState) SetIncomingRequest(req *localsend.PrepareUploadRequest) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.IncomingRequest = req
}

func (s *AppState) GetIncomingRequest() *localsend.PrepareUploadRequest {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.IncomingRequest
}

func (s *AppState) SetActiveSession(session *localsend.Session, isSending bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ActiveSession = session
	s.IsSending = isSending
}

func (s *AppState) GetActiveSession() (*localsend.Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ActiveSession, s.IsSending
}

func (s *AppState) ClearTransferState() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.SelectedFiles = nil
	s.TargetDevice = nil
	s.IncomingRequest = nil
	s.ActiveSession = nil
	s.CustomDownloadPath = ""
}

func (s *AppState) SetCustomDownloadPath(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.CustomDownloadPath = path
}

func (s *AppState) GetDownloadPath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.CustomDownloadPath != "" {
		return s.CustomDownloadPath
	}
	return s.Config.StartDirectory
}

func (s *AppState) SetPendingIncomingRequest(req *localsend.PrepareUploadRequest) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.PendingIncomingRequest = req
}

func (s *AppState) GetPendingIncomingRequest() *localsend.PrepareUploadRequest {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.PendingIncomingRequest
}

func (s *AppState) ClearPendingIncomingRequest() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.PendingIncomingRequest = nil
}

func (s *AppState) HasPendingIncomingRequest() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.PendingIncomingRequest != nil
}
