package share

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	ReceiveLinkLifetime          = 10 * time.Minute
	ReceiveDefaultMaxBytes int64 = 10 << 30
	ReceiveNoExpiryNotice        = "链接不会自动失效。任何持有链接且能连到本机的人都可以上传，用完后请关闭链接。"
)

type ReceiveStatus string

const (
	ReceiveActive ReceiveStatus = "receiving"
	ReceiveSaved  ReceiveStatus = "saved"
	ReceiveFailed ReceiveStatus = "failed"
)

type ReceivedFile struct {
	ID                         uint64 // Unique within one running server.
	Name, SavedName, Directory string
	IP, Error                  string
	Status                     ReceiveStatus
	StartedAt, FinishedAt      time.Time // FinishedAt is zero until the final result is known.
	Bytes, Total               int64     // Total is -1 for a request with no declared length.
}

type ReceiveOptions struct {
	Directory string
	Lifetime  time.Duration // Zero keeps the link open until revocation or server shutdown.
	MaxBytes  int64
	OnStart   func(ReceivedFile)
}

type ReceiveSessionStatus string

const (
	ReceiveOpen    ReceiveSessionStatus = "open"
	ReceiveRevoked ReceiveSessionStatus = "revoked"
	ReceiveExpired ReceiveSessionStatus = "expired"
)

type ReceiveSession struct {
	LinkPath, Directory string
	ExpiresAt           time.Time // Zero for a link without automatic expiry.
	MaxBytes            int64
	Status              ReceiveSessionStatus
	Files               []ReceivedFile
}

// The server mutex protects the inbox, sessions and transfer records.
type inbox struct {
	byPath      map[string]*receiveSession
	sessions    []*receiveSession // Creation order, including closed sessions.
	lastFileID  uint64
	revision    uint64
	guessWindow time.Time
	misses      map[string]int
}

type receiveSession struct {
	ReceiveSession // Files are appended in admission order under the server lock.
	onStart        func(ReceivedFile)
	inFlight       int
}

func (in *inbox) isOpen(session *receiveSession, now time.Time) bool {
	if session == nil || session.Status != ReceiveOpen {
		return false
	}
	if !session.ExpiresAt.IsZero() && !now.Before(session.ExpiresAt) {
		session.Status = ReceiveExpired
		in.revision++
		return false
	}
	return true
}

func (in *inbox) revoke(session *receiveSession, now time.Time) {
	if in.isOpen(session, now) {
		session.Status = ReceiveRevoked
		in.revision++
	}
}

// OpenReceive publishes an independent upload link and returns its path.
// OnStart runs outside the server lock when a file is accepted.
func (s *Server) OpenReceive(options ReceiveOptions) (string, error) {
	if !filepath.IsAbs(options.Directory) {
		return "", errors.New("接收目录必须是绝对路径")
	}
	if options.Lifetime < 0 {
		return "", errors.New("接收链接有效期不能为负数")
	}
	if options.MaxBytes <= 0 {
		return "", errors.New("单文件大小上限必须大于零")
	}
	space, err := ReceiveDirectorySpace(options.Directory)
	if err != nil {
		return "", err
	}
	if options.MaxBytes > space.MaxFileBytes() {
		return "", fmt.Errorf("单文件大小上限超过接收目录的可用空间（%d 字节）", space.Available)
	}
	probe, err := os.CreateTemp(options.Directory, ".hakolink-*")
	if err != nil {
		return "", fmt.Errorf("无法写入接收目录：%w", err)
	}
	if err := errors.Join(probe.Close(), os.Remove(probe.Name())); err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return "", net.ErrClosed
	}
	if s.inbox.byPath == nil {
		s.inbox.byPath = make(map[string]*receiveSession)
	}
	path := receivePrefix + rand.Text()
	for s.inbox.byPath[path] != nil {
		path = receivePrefix + rand.Text()
	}
	var expiresAt time.Time
	if options.Lifetime > 0 {
		expiresAt = time.Now().Add(options.Lifetime)
	}
	session := &receiveSession{
		ReceiveSession: ReceiveSession{
			LinkPath: path, Directory: options.Directory, ExpiresAt: expiresAt,
			MaxBytes: options.MaxBytes, Status: ReceiveOpen,
		},
		onStart: options.OnStart,
	}
	s.inbox.byPath[path] = session
	s.inbox.sessions = append(s.inbox.sessions, session)
	s.inbox.revision++
	return path, nil
}

// CloseReceive revokes admission for this path. Accepted files can finish.
func (s *Server) CloseReceive(linkPath string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inbox.revoke(s.inbox.byPath[linkPath], time.Now())
}

// ReceiveRevision lets the desktop poll for changes without copying file history.
func (s *Server) ReceiveRevision() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for _, session := range s.inbox.sessions {
		s.inbox.isOpen(session, now)
	}
	return s.inbox.revision
}

// ReceiveSnapshot returns all links and their files, both ordered newest first.
func (s *Server) ReceiveSnapshot() []ReceiveSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	rows := make([]ReceiveSession, len(s.inbox.sessions))
	for i, session := range s.inbox.sessions {
		s.inbox.isOpen(session, now)
		row := session.ReceiveSession
		row.Files = slices.Clone(session.Files)
		slices.Reverse(row.Files)
		rows[len(rows)-1-i] = row
	}
	return rows
}
