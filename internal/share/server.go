// Package share serves selected files and receives uploads on local IPv4 addresses.
package share

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sync"
	"time"

	"hakolink/internal/history"
	"hakolink/internal/lan"
)

type Server struct {
	addresses    []lan.Address
	port         uint16
	bindFailures []error
	http         *http.Server
	serveDone    chan error
	store        *history.Store

	// Order publishing, removal and HTTP history writes across the store and
	// the live links. Take historyMu before mu. Body writes only need mu.
	historyMu sync.Mutex
	mu        sync.Mutex
	files     map[string]*sharedFile
	byPath    map[string]*sharedFile // Published links, including temporarily unavailable sources.
	inbox     inbox
	closed    bool
	inFlight  sync.WaitGroup
	closeOnce sync.Once
	closeErr  error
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

// Close interrupts connections and waits for accepted requests and outstanding
// file selections to release their descriptors. It is safe to call repeatedly.
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		s.historyMu.Lock()
		s.mu.Lock()
		s.closed = true
		now := time.Now()
		for _, session := range s.inbox.sessions {
			s.inbox.revoke(session, now)
		}
		for _, f := range s.files {
			s.revoke(f)
		}
		s.mu.Unlock()
		s.historyMu.Unlock()
		closeErr := s.http.Close()
		// Serve closes its listener even if Close ran before it registered.
		for range s.addresses {
			if err := <-s.serveDone; !errors.Is(err, http.ErrServerClosed) {
				closeErr = errors.Join(closeErr, err)
			}
		}
		s.inFlight.Wait()
		s.closeErr = errors.Join(s.closeErr, closeErr, s.store.Err())
	})
	return s.closeErr
}
