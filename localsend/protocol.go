package localsend

import (
	"encoding/json"
)

const (
	ProtocolVersion = "2.1"
	DefaultPort     = 53317
	MulticastAddr   = "224.0.0.167:53317"
)

// DeviceType represents the type of device
type DeviceType string

const (
	DeviceTypeMobile   DeviceType = "mobile"
	DeviceTypeDesktop  DeviceType = "desktop"
	DeviceTypeWeb      DeviceType = "web"
	DeviceTypeHeadless DeviceType = "headless"
	DeviceTypeServer   DeviceType = "server"
)

// DeviceInfo represents a LocalSend device
type DeviceInfo struct {
	Alias        string     `json:"alias"`
	Version      string     `json:"version"`
	DeviceModel  string     `json:"deviceModel,omitempty"`
	DeviceType   DeviceType `json:"deviceType,omitempty"`
	Fingerprint  string     `json:"fingerprint"`
	Port         int        `json:"port"`
	Protocol     string     `json:"protocol"`
	Download     bool       `json:"download"`
	Announce     bool       `json:"announce,omitempty"`
	Announcement bool       `json:"announcement,omitempty"` // Some clients use this field too

	// Runtime fields (not serialized)
	IP       string `json:"-"`
	LastSeen int64  `json:"-"`
}

// FileType represents the type of file being transferred
type FileType string

const (
	FileTypeImage FileType = "image"
	FileTypeVideo FileType = "video"
	FileTypeAudio FileType = "audio"
	FileTypePDF   FileType = "pdf"
	FileTypeText  FileType = "text"
	FileTypeAPK   FileType = "apk"
	FileTypeOther FileType = "other"
)

// FileDTO represents file metadata in the protocol
type FileDTO struct {
	ID       string        `json:"id"`
	FileName string        `json:"fileName"`
	Size     int64         `json:"size"`
	FileType FileType      `json:"fileType"`
	SHA256   string        `json:"sha256,omitempty"`
	Preview  string        `json:"preview,omitempty"`
	Metadata *FileMetadata `json:"metadata,omitempty"`
}

// FileMetadata contains optional file metadata
// Note: Some clients send dates as ISO strings, others as Unix timestamps
type FileMetadata struct {
	Modified interface{} `json:"modified,omitempty"`
	Accessed interface{} `json:"accessed,omitempty"`
	Created  interface{} `json:"created,omitempty"`
}

// PrepareUploadRequest is sent by sender to initiate a transfer
type PrepareUploadRequest struct {
	Info  DeviceInfo         `json:"info"`
	Files map[string]FileDTO `json:"files"`
}

// PrepareUploadResponse is sent by receiver to accept/decline transfer
type PrepareUploadResponse struct {
	SessionID string            `json:"sessionId"`
	Files     map[string]string `json:"files"` // fileID -> token (empty = declined)
}

// PrepareDownloadRequest is sent to request files from a device
type PrepareDownloadRequest struct {
	Info      DeviceInfo `json:"info"`
	SessionID string     `json:"sessionId,omitempty"`
}

// PrepareDownloadResponse lists available files for download
type PrepareDownloadResponse struct {
	SessionID string             `json:"sessionId"`
	Files     map[string]FileDTO `json:"files"`
	Info      DeviceInfo         `json:"info,omitempty"`
}

// RegisterRequest is used for HTTP fallback registration
type RegisterRequest struct {
	Alias       string     `json:"alias"`
	Version     string     `json:"version"`
	DeviceModel string     `json:"deviceModel,omitempty"`
	DeviceType  DeviceType `json:"deviceType,omitempty"`
	Fingerprint string     `json:"fingerprint"`
	Port        int        `json:"port"`
	Protocol    string     `json:"protocol"`
	Download    bool       `json:"download"`
}

// CancelRequest is sent to cancel a transfer
type CancelRequest struct {
	SessionID string `json:"sessionId"`
}

// ErrorResponse represents an error from the server
type ErrorResponse struct {
	Message string `json:"message"`
}

// MarshalDeviceInfo marshals DeviceInfo to JSON bytes
func MarshalDeviceInfo(info *DeviceInfo) ([]byte, error) {
	return json.Marshal(info)
}

// UnmarshalDeviceInfo unmarshals JSON bytes to DeviceInfo
func UnmarshalDeviceInfo(data []byte) (*DeviceInfo, error) {
	var info DeviceInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

// DetectFileType determines the file type from extension
func DetectFileType(filename string) FileType {
	ext := ""
	for i := len(filename) - 1; i >= 0; i-- {
		if filename[i] == '.' {
			ext = filename[i:]
			break
		}
	}

	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".bmp", ".webp", ".svg", ".ico":
		return FileTypeImage
	case ".mp4", ".mkv", ".avi", ".mov", ".wmv", ".flv", ".webm":
		return FileTypeVideo
	case ".mp3", ".wav", ".flac", ".aac", ".ogg", ".wma", ".m4a":
		return FileTypeAudio
	case ".pdf":
		return FileTypePDF
	case ".txt", ".md", ".json", ".xml", ".csv", ".log":
		return FileTypeText
	case ".apk":
		return FileTypeAPK
	default:
		return FileTypeOther
	}
}
