package share

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"time"
)

var (
	errReceiveUnavailable = errors.New("receive link unavailable")
	errReceiveFirstByte   = errors.New("unable to read first upload byte")
	errReceiveBusy        = errors.New("an upload is already in progress")
)

// receiveTransfer checks the live session at the first byte (EOF for an empty
// file). Later revocation or removal does not interrupt an accepted transfer.
func (s *Server) receiveTransfer(ctx context.Context, session *receiveSession, ip, name string, source io.Reader, expected int64) (string, int64, error) {
	body := bufio.NewReader(source)
	_, err := body.Peek(1)

	s.mu.Lock()
	now := time.Now()
	if s.closed || !s.inbox.isOpen(session, now) {
		s.mu.Unlock()
		return "", 0, errReceiveUnavailable
	}
	if err != nil && (!errors.Is(err, io.EOF) || expected > 0) {
		s.mu.Unlock()
		return "", 0, fmt.Errorf("%w: %w", errReceiveFirstByte, err)
	}
	if session.singleUploadIs(ReceiveActive) {
		s.mu.Unlock()
		return "", 0, errReceiveBusy
	}
	s.inbox.lastFileID++
	started := ReceivedFile{
		ID:   s.inbox.lastFileID,
		Name: name, Directory: session.Directory, IP: ip, StartedAt: now,
		Total: expected, Status: ReceiveActive,
	}
	// Concurrent uploads can grow the slice. Keep the index across writes.
	fileIndex := len(session.Files)
	session.Files = append(session.Files, started)
	eventID := s.watch.start(TransferEvent{Upload: true, Name: name, IP: ip, Total: expected})
	s.inbox.revision++
	s.mu.Unlock()

	if session.onStart != nil {
		session.onStart(started)
	}
	savedName, err := saveReceived(ctx, session.Directory, name, body, expected, session.MaxBytes, func(delta int64) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		session.Files[fileIndex].Bytes += delta
		if eventID != 0 {
			s.watch.active[eventID].Bytes = uint64(session.Files[fileIndex].Bytes)
		}
		if !session.removed {
			s.inbox.revision++
		}
		if s.closed {
			return net.ErrClosed
		}
		return nil
	})

	s.mu.Lock()
	file := &session.Files[fileIndex]
	file.FinishedAt = time.Now()
	if err != nil {
		file.Status, file.Error = ReceiveFailed, err.Error()
	} else {
		file.Status, file.SavedName = ReceiveSaved, savedName
		if session.once {
			s.inbox.revoke(session, file.FinishedAt)
		}
	}
	if eventID != 0 {
		var path string
		if err == nil {
			path = filepath.Join(file.Directory, file.SavedName)
		}
		s.watch.finish(eventID, path, file.Error)
	}
	size := file.Bytes
	if !session.removed {
		s.inbox.revision++
	}
	s.mu.Unlock()
	return savedName, size, err
}
