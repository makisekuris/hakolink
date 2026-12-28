// Package headless runs foreground transfers without a terminal.
package headless

import "time"

// Event is one JSON Lines record. Byte counts distinguish zero from unknown.
type Event struct {
	Event        string    `json:"event"`
	Mode         string    `json:"mode,omitempty"`
	URLs         []string  `json:"urls,omitempty"`
	Port         uint16    `json:"port,omitempty"`
	ExpiresAt    time.Time `json:"expiresAt,omitzero"`
	MaxBytes     int64     `json:"maxBytes,omitempty"`
	MaxDownloads uint64    `json:"maxDownloads,omitempty"`
	TransferID   string    `json:"transferId,omitempty"`
	File         string    `json:"file,omitempty"`
	IP           string    `json:"ip,omitempty"`
	Bytes        *uint64   `json:"bytes,omitempty"`
	TotalBytes   *uint64   `json:"totalBytes,omitempty"`
	SavedPath    string    `json:"savedPath,omitempty"`
	Error        string    `json:"error,omitempty"`
	Reason       string    `json:"reason,omitempty"`
}
