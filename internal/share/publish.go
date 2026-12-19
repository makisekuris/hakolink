package share

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"mime"
	"net"
	"os"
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
// returned unchanged. A new allowance for the same item keeps its URL.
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
				if row.Source.Kind == SourceUnavailable || row.Source.Kind == SourceWaiting {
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
		row, retry, err := s.publish(path, saved, limits, f, nil)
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

func (s *Server) publish(path string, saved *history.File, limits history.ShareLimits, previous *sharedFile, expected *history.Summary) (row Share, retry bool, err error) {
	file, info, err := openRegularSource(path)
	if err != nil {
		return Share{}, false, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	publication, err := s.preparePublication(file, info, saved, limits)
	if err != nil {
		return Share{}, false, err
	}
	meta, link := publication.File, publication.Link

	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	s.mu.Lock()
	closed, current := s.closed, s.byPath[path]
	id := s.newDownloadID()
	s.mu.Unlock()
	if closed {
		return Share{}, false, net.ErrClosed
	}
	if current != nil && current != previous {
		return Share{}, true, nil
	}
	meta.SharedAt = time.Now()
	link.ID = id
	// The URL belongs to the item. An older transfer may still be finishing
	// under a different in-memory generation with the same public key.
	if old, ok := s.store.Lookup(path); ok && old.Link.ID != "" {
		if matchesSource(old.File, meta, old.Link, link.SampleSHA256) {
			link.ID = old.Link.ID
		} else if saved != nil {
			return Share{}, false, fmt.Errorf("%q 与上次分享的文件版本不符", path)
		}
	}
	if expected != nil {
		err = s.store.RecordGroupShare(*expected, meta, link)
	} else {
		err = s.store.RecordShare(meta, link)
	}
	if err != nil {
		return Share{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if current != nil {
		s.revoke(current)
	}
	return s.addDownload(id, meta, link, 0, SourceStatus{Kind: SourceOK}), false, nil
}

// Prepare only the source information. A folder import can close each handle
// as it goes and give every new file the same start time at commit.
func (s *Server) preparePublication(file *os.File, info os.FileInfo, saved *history.File, limits history.ShareLimits) (history.Publication, error) {
	meta, err := sourceMetadata(file, info)
	if err != nil {
		return history.Publication{}, err
	}
	if err := checkSavedSelection(saved, meta); err != nil {
		return history.Publication{}, err
	}
	meta.Limits = limits
	volume, relative, err := locateVolume(file.Name())
	if err != nil {
		return history.Publication{}, err
	}
	digest, err := fingerprint(file, info)
	if err != nil {
		return history.Publication{}, err
	}
	return history.Publication{File: meta, Link: history.Link{
		Enabled: true, SampleSHA256: digest, VolumeID: volume, RelativePath: relative,
		Port: s.port, PreferredPort: s.preferredPort,
	}}, nil
}

// Called with s.mu held. Draining transfers still own their in-memory IDs.
func (s *Server) newDownloadID() string {
	id := rand.Text()
	for s.files[id] != nil || s.byKey[id] != nil {
		id = rand.Text()
	}
	return id
}

// An idle link holds no descriptor, so it does not prevent ejecting its volume.
func (s *Server) addDownload(id string, meta history.File, link history.Link, used uint64, source SourceStatus) Share {
	safeName := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\\' {
			return '_'
		}
		return r
	}, meta.Name)
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": safeName})
	row := Share{
		File: meta, ID: id, LinkPath: downloadPrefix + link.ID,
		UsedRequests: used, Active: []Transfer{}, Source: source,
	}
	ctx, cancel := context.WithCancel(context.Background())
	f := &sharedFile{share: row, link: link, disposition: disposition, refs: 1, contentChanged: ctx, cancelReaders: cancel}
	s.files[id] = f
	s.byKey[link.ID] = f
	s.byPath[meta.Path] = f
	return row
}
