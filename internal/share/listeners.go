package share

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"hakolink/internal/history"
	"hakolink/internal/lan"
)

const (
	downloadPrefix = "/s/"
	receivePrefix  = "/r/"
)

type Link struct {
	Network lan.Address
	URL     string
}

// Start binds all distinct local addresses on one port. Port zero requests an
// OS-assigned port. A busy preferred port also selects an OS-assigned port.
func Start(addresses []lan.Address, port uint16, store *history.Store) (*Server, error) {
	loopback := lan.Loopback()
	seen := map[netip.Addr]bool{loopback.Prefix.Addr(): true}
	var candidates []lan.Address
	for _, address := range addresses {
		ip := address.Prefix.Addr()
		if !address.Prefix.IsValid() || !ip.Is4() || !(ip.IsPrivate() || ip.IsLoopback()) {
			return nil, fmt.Errorf("需要局域网或回环 IPv4 地址，收到 %v", address.Prefix)
		}
		if !seen[ip] {
			seen[ip] = true
			candidates = append(candidates, address)
		}
	}

	bound, err := reservePort(candidates, port, listenIPv4)
	if err != nil {
		return nil, err
	}
	s := &Server{
		addresses:    bound.addresses,
		port:         bound.port,
		bindFailures: bound.failures,
		store:        store,
		files:        make(map[string]*sharedFile),
		byPath:       make(map[string]*sharedFile),
	}
	s.http = &http.Server{
		Handler:           http.HandlerFunc(s.serveHTTP),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       time.Minute,
	}
	s.serveDone = make(chan error, len(bound.listeners))
	for _, listener := range bound.listeners {
		go func() { s.serveDone <- s.http.Serve(listener) }()
	}
	return s, nil
}

func listenIPv4(ip netip.Addr, port uint16) (*net.TCPListener, error) {
	return net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(netip.AddrPortFrom(ip, port)))
}

// Addresses returns successfully bound addresses in display order, loopback last.
func (s *Server) Addresses() []lan.Address { return slices.Clone(s.addresses) }

func (s *Server) Port() uint16 { return s.port }

func (s *Server) BindFailures() []error { return slices.Clone(s.bindFailures) }

// CheckedLinks rechecks the source at the point where the owner uses a download
// link. Receive links use their usual deadline check.
func (s *Server) CheckedLinks(linkPath string) []Link {
	if id, ok := strings.CutPrefix(linkPath, downloadPrefix); ok {
		s.mu.Lock()
		f := s.files[id]
		if s.closed || !s.downloadOpen(f, time.Now()) {
			s.mu.Unlock()
			return nil
		}
		f.refs++
		s.inFlight.Add(1)
		s.mu.Unlock()
		defer s.inFlight.Done()
		s.checkSource(f)
		s.mu.Lock()
		s.dropRef(f)
		s.mu.Unlock()
	}
	return s.Links(linkPath)
}

// Links returns the last checked state without accessing the filesystem.
func (s *Server) Links(linkPath string) []Link {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	if id, ok := strings.CutPrefix(linkPath, downloadPrefix); ok {
		file := s.files[id]
		if !s.downloadOpen(file, time.Now()) || file.share.Source.Kind == SourceUnavailable {
			return nil
		}
	} else if !s.inbox.isOpen(s.inbox.byPath[linkPath], time.Now()) {
		return nil
	}
	links := make([]Link, len(s.addresses))
	for i, address := range s.addresses {
		endpoint := netip.AddrPortFrom(address.Prefix.Addr(), s.port)
		links[i] = Link{Network: address, URL: endpointURL(endpoint, linkPath)}
	}
	return links
}

func endpointURL(endpoint netip.AddrPort, path string) string {
	ip := endpoint.Addr().Unmap()
	host := ip.String()
	if endpoint.Port() != 80 {
		host = netip.AddrPortFrom(ip, endpoint.Port()).String()
	}
	return "http://" + host + path
}
