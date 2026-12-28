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
	Key       string        // Empty selects an unused random key.
	Lifetime  time.Duration // Zero sets no deadline.
	MaxBytes  int64
	Once      bool // Accept one upload at a time and close permanently after the first save.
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
	// Removed sessions leave a nil entry to reserve the path.
	byPath      map[string]*receiveSession
	sessions    []*receiveSession // Creation order, including closed sessions.
	lastFileID  uint64
	revision    uint64
	guessWindow time.Time
	misses      map[string]int
}

type receiveSession struct {
	ReceiveSession // Files are appended in admission order under the server lock.
	uploadToken    string
	onStart        func(ReceivedFile)
	once           bool
	inFlight       int
	removed        bool
}

// A single-use session can append another record only after a failed upload.
func (session *receiveSession) singleUploadIs(status ReceiveStatus) bool {
	return session.once && len(session.Files) > 0 && session.Files[len(session.Files)-1].Status == status
}

// New and renewed links both use a zero deadline for an unlimited lifetime.
func receiveDeadline(now time.Time, lifetime time.Duration) time.Time {
	if lifetime == 0 {
		return time.Time{}
	}
	return now.Add(lifetime)
}

func (in *inbox) expire(session *receiveSession, now time.Time) {
	if session.Status != ReceiveExpired && !session.ExpiresAt.IsZero() && !now.Before(session.ExpiresAt) {
		session.Status = ReceiveExpired
		in.revision++
	}
}

func (in *inbox) isOpen(session *receiveSession, now time.Time) bool {
	if session == nil || session.removed {
		return false
	}
	in.expire(session, now)
	return session.Status == ReceiveOpen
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
	if err := ValidateReceiveKey(options.Key); err != nil {
		return "", err
	}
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
	path, err := s.inbox.newReceivePath(options.Key)
	if err != nil {
		return "", err
	}
	session := &receiveSession{
		ReceiveSession: ReceiveSession{
			LinkPath: path, Directory: options.Directory, ExpiresAt: receiveDeadline(time.Now(), options.Lifetime),
			MaxBytes: options.MaxBytes, Status: ReceiveOpen,
		},
		uploadToken: rand.Text(),
		onStart:     options.OnStart,
		once:        options.Once,
	}
	s.inbox.byPath[path] = session
	s.inbox.sessions = append(s.inbox.sessions, session)
	s.inbox.revision++
	return path, nil
}

// SetReceiveOpen changes whether linkPath accepts new uploads. Closing a link
// preserves its path, records and original deadline so it can be reopened
// before expiry. It returns false when the request cannot be applied.
func (s *Server) SetReceiveOpen(linkPath string, open bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	session := s.inbox.byPath[linkPath]
	if session == nil {
		return false
	}
	now := time.Now()
	in := &s.inbox
	if !open {
		in.revoke(session, now)
		return true
	}
	in.expire(session, now)
	if session.Status == ReceiveExpired || session.singleUploadIs(ReceiveSaved) {
		return false
	}
	if session.Status == ReceiveRevoked {
		session.Status = ReceiveOpen
		in.revision++
	}
	return true
}

// RenewReceive reopens an expired link with a new lifetime. The path, key and
// session history stay unchanged, and accepted uploads keep their session
// pointer while the link is renewed. A zero lifetime means no expiry.
func (s *Server) RenewReceive(linkPath string, lifetime time.Duration) bool {
	if lifetime < 0 {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	session := s.inbox.byPath[linkPath]
	if session == nil {
		return false
	}

	now := time.Now()
	s.inbox.expire(session, now)
	if session.Status != ReceiveExpired || session.singleUploadIs(ReceiveSaved) {
		return false
	}

	session.ExpiresAt = receiveDeadline(now, lifetime)
	session.Status = ReceiveOpen
	s.inbox.revision++
	return true
}

// CloseReceive revokes admission for this path. Accepted files can finish.
// It remains as the compatibility entry point used by the terminal UI.
func (s *Server) CloseReceive(linkPath string) {
	s.SetReceiveOpen(linkPath, false)
}

// RemoveReceive permanently removes this path from the visible session list
// and from admission. Accepted files keep their session pointer and can finish
// without recreating the removed row.
func (s *Server) RemoveReceive(linkPath string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session := s.inbox.byPath[linkPath]
	if session == nil {
		return
	}
	s.inbox.byPath[linkPath] = nil
	session.removed = true
	s.inbox.sessions = slices.DeleteFunc(s.inbox.sessions, func(candidate *receiveSession) bool {
		return candidate == session
	})
	s.inbox.revision++
}

// ReceiveRevision lets the desktop poll for changes without copying file history.
func (s *Server) ReceiveRevision() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for _, session := range s.inbox.sessions {
		s.inbox.expire(session, now)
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
		s.inbox.expire(session, now)
		row := session.ReceiveSession
		row.Files = slices.Clone(session.Files)
		slices.Reverse(row.Files)
		rows[len(rows)-1-i] = row
	}
	return rows
}
