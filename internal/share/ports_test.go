package share

import (
	"errors"
	"net"
	"net/netip"
	"slices"
	"syscall"
	"testing"

	"hakolink/internal/lan"
)

func TestDynamicPortRetriesReleaseEveryAttempt(t *testing.T) {
	second := lan.Address{Prefix: netip.MustParsePrefix("192.168.1.2/24")}
	var locals []*net.TCPListener
	listen := func(ip netip.Addr, port uint16) (*net.TCPListener, error) {
		if ip == second.Prefix.Addr() {
			// Force contention on the port chosen for this particular attempt.
			if got := locals[len(locals)-1].Addr().(*net.TCPAddr).AddrPort().Port(); port != got {
				t.Fatalf("LAN bind on %d, loopback bound %d", port, got)
			}
			return nil, &net.OpError{Op: "listen", Net: "tcp4", Err: syscall.EADDRINUSE}
		}
		if port != 0 || len(locals) >= maxDynamicPortAttempts {
			t.Fatalf("unexpected attempt %d on port %d", len(locals)+1, port)
		}
		listener, err := listenIPv4(ip, port)
		if err == nil {
			locals = append(locals, listener)
		}
		return listener, err
	}
	bound, err := reservePort([]lan.Address{second}, 0, 0, listen)
	if !errors.Is(err, syscall.EADDRINUSE) || len(bound.listeners) != 0 || len(locals) != maxDynamicPortAttempts {
		t.Fatalf("after %d attempts: bound %+v, error %v", len(locals), bound, err)
	}
	for _, listener := range locals {
		if err := listener.Close(); !errors.Is(err, net.ErrClosed) {
			t.Errorf("unsuccessful trial still held %v: %v", listener.Addr(), err)
		}
	}
}

func TestNonConflictBindErrors(t *testing.T) {
	unavailable := lan.Address{Prefix: netip.MustParsePrefix("10.10.0.9/24")}
	loopback := lan.Loopback()
	var tries int
	listen := func(ip netip.Addr, port uint16) (*net.TCPListener, error) {
		if ip == unavailable.Prefix.Addr() {
			addr := net.TCPAddrFromAddrPort(netip.AddrPortFrom(ip, port))
			return nil, &net.OpError{Op: "listen", Net: "tcp4", Addr: addr, Err: syscall.EADDRNOTAVAIL}
		}
		tries++
		return listenIPv4(ip, port)
	}
	bound, err := reservePort([]lan.Address{unavailable}, 0, 0, listen)
	if err != nil {
		t.Fatal(err)
	}
	for _, listener := range bound.listeners {
		t.Cleanup(func() { listener.Close() })
	}
	if tries != 1 || !slices.Equal(bound.addresses, []lan.Address{loopback}) ||
		len(bound.failures) != 1 || !errors.Is(bound.failures[0], syscall.EADDRNOTAVAIL) {
		t.Fatalf("unavailable interface: %d attempts, addresses %+v, failures %v", tries, bound.addresses, bound.failures)
	}

	tries = 0
	_, err = reservePort(nil, DefaultPort, 0, func(netip.Addr, uint16) (*net.TCPListener, error) {
		tries++
		return nil, syscall.EACCES
	})
	if tries != 1 || !errors.Is(err, syscall.EACCES) {
		t.Fatalf("loopback permission failure: %d attempts, error %v", tries, err)
	}
}
