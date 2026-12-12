package share

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"mime"
	"net"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"hakolink/internal/history"
)

// Share selects the current file at path. A changed file gets a new URL.
func (s *Server) Share(path string) (Share, error) {
	return s.ShareWithLimits(path, history.ShareLimits{})
}

// ShareWithLimits selects the current file at path and applies limits to a new
// download generation. A live generation with the same source and limits is
// returned unchanged; changing limits publishes a fresh URL.
func (s *Server) ShareWithLimits(path string, limits history.ShareLimits) (Share, error) {
	return s.shareFile(path, nil, limits)
}

// ShareSaved enables sharing for a file in the owner's list only if the
// descriptor opened for downloads matches the saved version.
func (s *Server) ShareSaved(file history.File) (Share, error) {
	return s.shareFile(file.Path, &file, file.Limits)
}

func (s *Server) shareFile(path string, saved *history.File, limits history.ShareLimits) (Share, error) {
	if err := limits.Validate(); err != nil {
		return Share{}, err
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return Share{}, err
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return Share{}, net.ErrClosed
	}
	s.inFlight.Add(1)
	s.mu.Unlock()
	defer s.inFlight.Done()

	for {
		s.mu.Lock()
		f := s.byPath[path]
		if f != nil {
			f.refs++
		}
		s.mu.Unlock()
		if f != nil {
			s.checkSource(f)
			s.mu.Lock()
			open := s.downloadOpen(f, time.Now())
			row := f.snapshot()
			s.dropRef(f)
			s.mu.Unlock()
			if open {
				if row.Source.Kind == SourceUnavailable {
					return Share{}, errors.New(row.Source.Detail)
				}
				if err := checkSavedSelection(saved, row.File); err != nil {
					return Share{}, err
				}
				if row.Limits == limits {
					return row, nil
				}
			}
		}
		row, retry, err := s.publish(path, saved, limits, f)
		if err != nil || !retry {
			return row, err
		}
		// Another selection published this path while we opened it. Check that
		// generation before returning its URL.
	}
}

func checkSavedSelection(saved *history.File, current history.File) error {
	if saved != nil && compareSource(*saved, current).Kind != SourceOK {
		return fmt.Errorf("%q 与上次分享的文件版本不符", current.Path)
	}
	return nil
}

func (s *Server) publish(path string, saved *history.File, limits history.ShareLimits, previous *sharedFile) (row Share, retry bool, err error) {
	file, info, err := openRegularSource(path)
	if err != nil {
		return Share{}, false, err
	}
	defer func() {
		if row.ID == "" {
			err = errors.Join(err, file.Close())
		}
	}()
	meta, err := sourceMetadata(file, info)
	if err != nil {
		return Share{}, false, err
	}
	if err := checkSavedSelection(saved, meta); err != nil {
		return Share{}, false, err
	}
	meta.Limits = limits
	safeName := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\\' {
			return '_'
		}
		return r
	}, meta.Name)
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": safeName})

	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	s.mu.Lock()
	closed, current := s.closed, s.byPath[path]
	s.mu.Unlock()
	if closed {
		return Share{}, false, net.ErrClosed
	}
	if current != nil && current != previous {
		return Share{}, true, nil
	}
	meta.SharedAt = time.Now()
	if err := s.store.RecordShare(meta); err != nil {
		return Share{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := rand.Text()
	for s.files[id] != nil {
		id = rand.Text()
	}
	if current != nil {
		s.revoke(current)
	}
	row = Share{
		File: meta, ID: id, LinkPath: downloadPrefix + id,
		Active: []Transfer{}, Source: SourceStatus{Kind: SourceOK},
	}
	ctx, cancel := context.WithCancel(context.Background())
	f := &sharedFile{share: row, file: file, disposition: disposition, refs: 1, contentChanged: ctx, cancelReaders: cancel}
	s.files[id] = f
	s.byPath[path] = f
	return row, false, nil
}
