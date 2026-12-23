package share

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"hakolink/internal/lan"
)

func startTestServer(t *testing.T, addresses []lan.Address, port uint16) *Server {
	t.Helper()
	s, err := Start(addresses, port, memoryStore(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func secondTestAddress(t *testing.T) lan.Address {
	t.Helper()
	addresses, err := lan.Discover()
	if err != nil {
		t.Log(err)
	}
	for _, address := range addresses {
		if address.Prefix.Addr().IsPrivate() {
			return address
		}
	}
	// Hosts without a private interface may still route all of 127.0.0.0/8.
	alias := lan.Address{Prefix: netip.MustParsePrefix("127.0.0.2/8"), Label: "loopback alias"}
	listener, err := listenIPv4(alias.Prefix.Addr(), 0)
	if err != nil {
		t.Skipf("a second local IPv4 address is unavailable: %v", err)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return alias
}

func TestStartValidatesAllAddressesBeforeBinding(t *testing.T) {
	s := startTestServer(t, nil, 0)
	if got := s.Addresses(); !slices.Equal(got, []lan.Address{lan.Loopback()}) || s.Port() == 0 {
		t.Fatalf("empty configuration bound %+v on port %d", got, s.Port())
	}
	store := memoryStore(t)
	prefixes := []netip.Prefix{{}, netip.PrefixFrom(netip.MustParseAddr("192.168.1.2"), 33)}
	for _, raw := range []string{"0.0.0.0/0", "203.0.113.1/24", "169.254.1.1/16", "::1/128", "::ffff:127.0.0.1/128", "fd00::1/64"} {
		prefixes = append(prefixes, netip.MustParsePrefix(raw))
	}
	for _, prefix := range prefixes {
		addresses := []lan.Address{lan.Loopback(), {Prefix: prefix}}
		other, err := Start(addresses, s.Port(), store)
		if err == nil {
			other.Close()
			t.Fatalf("accepted %v", prefix)
		}
		var bindError *net.OpError
		if errors.As(err, &bindError) {
			t.Fatalf("attempted to listen before rejecting %v: %v", prefix, err)
		}
	}
}

func TestExactListenPortConflictAndAddressOrder(t *testing.T) {
	busy := startTestServer(t, nil, 0).Port()
	addresses := []lan.Address{lan.Loopback(), secondTestAddress(t)}
	opts := ListenOptions{Exact: true, StrictPort: true}
	if s, err := StartWithOptions(addresses, busy, memoryStore(t), opts); err == nil {
		s.Close()
		t.Fatalf("strict bind to busy port %d succeeded", busy)
	} else if !portInUse(err) {
		t.Fatalf("strict bind failed with %v", err)
	}

	opts.StrictPort = false
	s, err := StartWithOptions(addresses, busy, memoryStore(t), opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if s.Port() == 0 || s.Port() == busy || !slices.Equal(s.Addresses(), addresses) {
		t.Fatalf("fallback bound %+v on port %d", s.Addresses(), s.Port())
	}
}

func TestLANPortConflictReleasesTrialListeners(t *testing.T) {
	second := secondTestAddress(t)
	ip := second.Prefix.Addr()
	occupied, err := listenIPv4(ip, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { occupied.Close() })
	port := occupied.Addr().(*net.TCPAddr).AddrPort().Port()
	s := startTestServer(t, []lan.Address{second, second}, port)
	if s.Port() == port || s.Port() == 0 || len(s.BindFailures()) != 0 ||
		!slices.Equal(s.Addresses(), []lan.Address{second, lan.Loopback()}) {
		t.Fatalf("LAN conflict at %d: selected %d, addresses %+v, failures %v", port, s.Port(), s.Addresses(), s.BindFailures())
	}
	// The preferred port was available on loopback. Its trial socket must
	// already be closed, while the server is still serving the replacement.
	released, err := listenIPv4(lan.Loopback().Prefix.Addr(), port)
	if err != nil {
		t.Fatalf("loopback still holds the rejected candidate port: %v", err)
	}
	if err := released.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := occupied.Close(); err != nil {
		t.Fatal(err)
	}
	// Rebinding the same two addresses also checks that immediate Close waits
	// for Serve goroutines that have not yet registered their listeners.
	for range 2 {
		s = startTestServer(t, []lan.Address{second}, port)
		if errs := s.BindFailures(); len(errs) != 0 || len(s.Addresses()) != 2 || s.Port() != port {
			t.Fatalf("restart selected %d, want available port %d on both addresses: %v", s.Port(), port, errs)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMultipleListenersShareDownloadsAndUploads(t *testing.T) {
	second := secondTestAddress(t)
	duplicate := second
	duplicate.Prefix = netip.PrefixFrom(second.Prefix.Addr(), 32)
	duplicate.Label = "duplicate"
	busy := startTestServer(t, nil, 0).Port()
	s := startTestServer(t, []lan.Address{lan.Loopback(), second, duplicate, lan.Loopback()}, busy)
	wantAddresses := []lan.Address{second, lan.Loopback()}
	if s.Port() == busy || s.Port() == 0 || !slices.Equal(s.Addresses(), wantAddresses) || len(s.BindFailures()) != 0 {
		t.Fatalf("loopback conflict at %d: selected %d, addresses %+v, failures %v", busy, s.Port(), s.Addresses(), s.BindFailures())
	}
	const data = "shared content"
	path, file := addFile(t, s, "download.txt", []byte(data))
	dir := t.TempDir()
	receivePath := openTestReceive(t, s, ReceiveOptions{Directory: dir, Lifetime: ReceiveLinkLifetime, MaxBytes: 1024})
	downloads, uploads := s.Links(file.LinkPath), s.Links(receivePath)
	if len(downloads) != 2 || len(uploads) != 2 || file.LinkPath != "/s/"+file.ID {
		t.Fatalf("download links %+v, receive links %+v", downloads, uploads)
	}

	// Dial these numeric local addresses directly, including on hosts with an HTTP proxy.
	client := &http.Client{Transport: &http.Transport{}, Timeout: 5 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	request := func(method, target, origin string, wantStatus int) string {
		t.Helper()
		var body io.Reader
		if method == http.MethodPost {
			body = strings.NewReader(data)
		}
		req, err := http.NewRequestWithContext(t.Context(), method, target, body)
		if err != nil {
			t.Fatal(err)
		}
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/octet-stream")
			req.Header.Set("Origin", origin)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		result, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != wantStatus {
			t.Fatalf("%s %s from %q = %d %q, %v", method, target, origin, resp.StatusCode, result, err)
		}
		return string(result)
	}
	for i, address := range wantAddresses {
		origin := fmt.Sprintf("http://%s:%d", address.Prefix.Addr(), s.Port())
		if downloads[i] != (Link{Network: address, URL: origin + file.LinkPath}) ||
			uploads[i] != (Link{Network: address, URL: origin + receivePath}) {
			t.Fatalf("address %+v produced download %+v and upload %+v", address, downloads[i], uploads[i])
		}
		if got := request("GET", downloads[i].URL, "", 200); got != data {
			t.Fatalf("download = %q", got)
		}
		request("GET", uploads[i].URL, "", 200)
		name := fmt.Sprintf("from-%d.txt", i)
		target := uploads[i].URL + "?name=" + name
		otherOrigin := strings.TrimSuffix(uploads[1-i].URL, receivePath)
		request("POST", target, otherOrigin, 403)
		request("POST", target, origin, 201)
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != data {
			t.Fatalf("%s received %q, %v", target, got, err)
		}
	}
	s.inFlight.Wait()
	if rows := s.Snapshot(); len(rows) != 1 || rows[0].Completed != 2 || rows[0].BytesSent != 2*uint64(len(data)) {
		t.Fatalf("shared download counters = %+v", rows)
	}
	if len(s.store.Downloads(path)) != 2 || len(s.ReceiveSnapshot()[0].Files) != 2 {
		t.Fatal("cross-address transfers were not recorded together")
	}
	s.Revoke(file.ID)
	s.CloseReceive(receivePath)
	if s.Links(file.LinkPath) != nil || s.Links(receivePath) != nil {
		t.Fatal("revoked links are still available for copying")
	}
	for i := range wantAddresses {
		request("GET", downloads[i].URL, "", 404)
		request("GET", uploads[i].URL, "", 404)
	}
}
