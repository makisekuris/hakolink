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
	addresses     []lan.Address
	port          uint16
	preferredPort uint16
	bindFailures  []error
	http          *http.Server
	serveDone     chan error
	store         *history.Store

	// Order publishing, removal and HTTP history writes across the store and
	// the live links. Take historyMu before mu. Body writes only need mu.
	historyMu    sync.Mutex
	mu           sync.Mutex
	files        map[string]*sharedFile       // All generations, including those still draining.
	byKey        map[string]*sharedFile       // Only the current publication for each URL.
	byPath       map[string]*sharedFile       // Published links, including temporarily unavailable sources.
	pendingBatch map[string]*groupBatchTicket // Unclaimed tickets, keyed by random token.
	inbox        inbox
	closed       bool
	inFlight     sync.WaitGroup
	closeOnce    sync.Once
	closeErr     error
}

// Start reuses a published port when possible and verifies saved downloads
// in the background. A changed preference overrides the previous port.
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

	catalog := store.Catalog()
	saved := restorableLinks(catalog.Files, time.Now())
	var previous uint16
	if len(saved) > 0 && saved[0].Link.PreferredPort == port {
		previous = saved[0].Link.Port
	} else if len(saved) == 0 {
		// An open group page has an address even when all files are off.
		var latest history.GroupLink
		for _, g := range catalog.Groups {
			if g.Link.Enabled && g.Link.OpenedAt.After(latest.OpenedAt) {
				latest = g.Link
			}
		}
		if latest.PreferredPort == port {
			previous = latest.Port
		}
	}
	bound, err := reservePort(candidates, port, previous, listenIPv4)
	if err != nil {
		return nil, err
	}
	s := &Server{
		addresses:     bound.addresses,
		port:          bound.port,
		preferredPort: port,
		bindFailures:  bound.failures,
		store:         store,
		files:         make(map[string]*sharedFile),
		byKey:         make(map[string]*sharedFile),
		byPath:        make(map[string]*sharedFile),
	}
	toCheck := make([]*sharedFile, 0, len(saved))
	for _, row := range saved {
		s.addDownload(row.Link.ID, row.File, row.Link, row.UsedRequests, SourceStatus{
			Kind: SourceWaiting, Detail: "正在校验源文件，校验通过后将自动恢复共享。",
		})
		toCheck = append(toCheck, s.byKey[row.Link.ID])
	}
	s.scheduleChecks(toCheck)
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

// Close preserves published downloads for the next launch. Upload links are
// always scoped to this service instance.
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
