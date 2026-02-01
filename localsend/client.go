package localsend

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Client handles outbound LocalSend requests
type Client struct {
	httpClient *http.Client
	deviceInfo *DeviceInfo
	sessions   *SessionManager

	// Progress callback
	OnProgress func(sessionID, fileID string, transferred int64)
}

// NewClient creates a new LocalSend client
func NewClient(deviceInfo *DeviceInfo, sessions *SessionManager) *Client {
	return &Client{
		httpClient: &http.Client{
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{
					InsecureSkipVerify: true, // LocalSend uses self-signed certs
				},
			},
			Timeout: 60 * time.Second,
		},
		deviceInfo: deviceInfo,
		sessions:   sessions,
	}
}

// GetDeviceInfo fetches device info from a remote device
func (c *Client) GetDeviceInfo(ctx context.Context, device *DeviceInfo) (*DeviceInfo, error) {
	url := fmt.Sprintf("https://%s:%d/api/localsend/v2/info", device.IP, device.Port)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	var info DeviceInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, err
	}

	info.IP = device.IP
	return &info, nil
}

// Register registers with a remote device (HTTP fallback discovery)
func (c *Client) Register(ctx context.Context, device *DeviceInfo) (*DeviceInfo, error) {
	url := fmt.Sprintf("https://%s:%d/api/localsend/v2/register", device.IP, device.Port)

	reqBody := RegisterRequest{
		Alias:       c.deviceInfo.Alias,
		Version:     c.deviceInfo.Version,
		DeviceModel: c.deviceInfo.DeviceModel,
		DeviceType:  c.deviceInfo.DeviceType,
		Fingerprint: c.deviceInfo.Fingerprint,
		Port:        c.deviceInfo.Port,
		Protocol:    c.deviceInfo.Protocol,
		Download:    c.deviceInfo.Download,
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("registration failed: %d", resp.StatusCode)
	}

	var info DeviceInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, err
	}

	info.IP = device.IP
	return &info, nil
}

// PrepareUpload prepares to send files to a remote device
func (c *Client) PrepareUpload(ctx context.Context, device *DeviceInfo, files []string) (*Session, error) {
	log.Printf("[Client] PrepareUpload to %s (%s:%d)", device.Alias, device.IP, device.Port)
	log.Printf("[Client] Files to send: %v", files)

	// Build file DTOs
	fileDTOs := make(map[string]FileDTO)
	for i, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			log.Printf("[Client] Failed to stat file %s: %v", path, err)
			return nil, fmt.Errorf("failed to stat file %s: %w", path, err)
		}

		fileID := fmt.Sprintf("file_%d", i)
		fileDTOs[fileID] = FileDTO{
			ID:       fileID,
			FileName: filepath.Base(path),
			Size:     info.Size(),
			FileType: DetectFileType(path),
		}
		log.Printf("[Client] File %s: %s (%d bytes)", fileID, filepath.Base(path), info.Size())
	}

	// Create request
	reqBody := PrepareUploadRequest{
		Info:  *c.deviceInfo,
		Files: fileDTOs,
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		log.Printf("[Client] Failed to marshal request: %v", err)
		return nil, err
	}

	log.Printf("[Client] Request body: %s", string(body))

	url := fmt.Sprintf("https://%s:%d/api/localsend/v2/prepare-upload", device.IP, device.Port)
	log.Printf("[Client] Sending to: %s", url)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		log.Printf("[Client] Failed to create request: %v", err)
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		log.Printf("[Client] HTTP request failed: %v", err)
		return nil, err
	}
	defer resp.Body.Close()

	log.Printf("[Client] Response status: %d", resp.StatusCode)

	if resp.StatusCode == http.StatusForbidden {
		log.Printf("[Client] Transfer declined by recipient")
		return nil, fmt.Errorf("transfer declined by recipient")
	}

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		log.Printf("[Client] Prepare upload failed: %d - %s", resp.StatusCode, string(respBody))
		return nil, fmt.Errorf("prepare upload failed: %d", resp.StatusCode)
	}

	var uploadResp PrepareUploadResponse
	if err := json.NewDecoder(resp.Body).Decode(&uploadResp); err != nil {
		log.Printf("[Client] Failed to decode response: %v", err)
		return nil, err
	}

	log.Printf("[Client] Got session ID: %s", uploadResp.SessionID)
	log.Printf("[Client] Got tokens: %v", uploadResp.Files)

	// Create local session for tracking
	session, err := c.sessions.CreateSession(device, fileDTOs, true)
	if err != nil {
		log.Printf("[Client] Failed to create session: %v", err)
		return nil, err
	}

	// Store remote session ID and tokens
	session.ID = uploadResp.SessionID
	session.Tokens = uploadResp.Files

	// Store file paths in session metadata for upload
	for i, path := range files {
		fileID := fmt.Sprintf("file_%d", i)
		session.mu.Lock()
		if fp, exists := session.Files[fileID]; exists {
			// Store the full path for later use
			fp.FileName = path // Temporarily store full path
		}
		session.mu.Unlock()
	}

	log.Printf("[Client] PrepareUpload successful")
	return session, nil
}

// UploadFile uploads a single file to the remote device
func (c *Client) UploadFile(ctx context.Context, device *DeviceInfo, session *Session, fileID string, filePath string) error {
	session.mu.RLock()
	token := session.Tokens[fileID]
	fileProgress := session.Files[fileID]
	session.mu.RUnlock()

	if token == "" {
		return fmt.Errorf("no token for file %s", fileID)
	}

	// Open file
	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	// Get file size
	stat, err := file.Stat()
	if err != nil {
		return fmt.Errorf("failed to stat file: %w", err)
	}

	// Create progress reader
	progressReader := &progressReader{
		reader: file,
		total:  stat.Size(),
		onProgress: func(n int64) {
			session.UpdateFileProgress(fileID, n)
			if c.OnProgress != nil {
				c.OnProgress(session.ID, fileID, n)
			}
		},
	}

	// Build URL
	url := fmt.Sprintf("https://%s:%d/api/localsend/v2/upload?sessionId=%s&fileId=%s&token=%s",
		device.IP, device.Port, session.ID, fileID, token)

	// Create request
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, progressReader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.ContentLength = stat.Size()

	// Update status
	session.SetFileStatus(fileID, TransferInProgress, nil)

	// Send request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		session.SetFileStatus(fileID, TransferFailed, err)
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("upload failed: %d", resp.StatusCode)
		session.SetFileStatus(fileID, TransferFailed, err)
		return err
	}

	session.SetFileStatus(fileID, TransferCompleted, nil)
	fileProgress.SetTransferred(stat.Size())

	return nil
}

// UploadFiles uploads all files in a session
func (c *Client) UploadFiles(ctx context.Context, device *DeviceInfo, session *Session, filePaths []string) error {
	log.Printf("[Client] Starting upload of %d files", len(filePaths))
	session.Status = TransferInProgress

	for i, filePath := range filePaths {
		fileID := fmt.Sprintf("file_%d", i)
		log.Printf("[Client] Uploading file %d: %s", i, filePath)
		if err := c.UploadFile(ctx, device, session, fileID, filePath); err != nil {
			log.Printf("[Client] Upload failed for %s: %v", filePath, err)
			session.Status = TransferFailed
			return err
		}
		log.Printf("[Client] Uploaded file %d successfully", i)
	}

	log.Printf("[Client] All files uploaded successfully")
	session.Status = TransferCompleted
	return nil
}

// Cancel cancels a transfer session
func (c *Client) Cancel(ctx context.Context, device *DeviceInfo, sessionID string) error {
	url := fmt.Sprintf("https://%s:%d/api/localsend/v2/cancel?sessionId=%s",
		device.IP, device.Port, sessionID)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return nil
}

// progressReader wraps a reader to report progress
type progressReader struct {
	reader     io.Reader
	total      int64
	read       int64
	onProgress func(int64)
}

func (r *progressReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if n > 0 {
		r.read += int64(n)
		if r.onProgress != nil {
			r.onProgress(r.read)
		}
	}
	return n, err
}
