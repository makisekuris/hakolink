package share

import (
	"net/netip"
	"strings"
	"time"

	"hakolink/internal/lan"
)

type Link struct {
	Network lan.Address
	URL     string
}

// CheckedLinks rechecks the source at the point where the owner uses a download
// link. Receive links use their usual deadline check.
func (s *Server) CheckedLinks(linkPath string) []Link {
	if id, ok := strings.CutPrefix(linkPath, downloadPrefix); ok {
		f := s.acquireDownload(id)
		if f == nil {
			return nil
		}
		defer s.releaseDownload(f)
		s.checkSource(f)
	}
	return s.Links(linkPath)
}

// Links returns the last checked state without accessing the filesystem.
func (s *Server) Links(linkPath string) []Link {
	if !s.linkOpen(linkPath) {
		return nil
	}
	links := make([]Link, len(s.addresses))
	for i, address := range s.addresses {
		endpoint := netip.AddrPortFrom(address.Prefix.Addr(), s.port)
		links[i] = Link{Network: address, URL: endpointURL(endpoint, linkPath)}
	}
	return links
}

func (s *Server) linkOpen(linkPath string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	now := time.Now()
	if id, ok := strings.CutPrefix(linkPath, downloadPrefix); ok {
		file := s.byKey[id]
		return s.downloadOpen(file, now) && file.share.Source.Kind == SourceOK
	}
	return s.inbox.isOpen(s.inbox.byPath[linkPath], now)
}

func endpointURL(endpoint netip.AddrPort, path string) string {
	ip := endpoint.Addr().Unmap()
	host := ip.String()
	if endpoint.Port() != 80 {
		host = netip.AddrPortFrom(ip, endpoint.Port()).String()
	}
	return "http://" + host + path
}
