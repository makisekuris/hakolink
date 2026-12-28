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
	bound, err := reservePort([]lan.Address{second}, 0, 0, ListenOptions{}, listen)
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
	bound, err := reservePort([]lan.Address{unavailable}, 0, 0, ListenOptions{}, listen)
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
	_, err = reservePort(nil, DefaultPort, 0, ListenOptions{}, func(netip.Addr, uint16) (*net.TCPListener, error) {
		tries++
		return nil, syscall.EACCES
	})
	if tries != 1 || !errors.Is(err, syscall.EACCES) {
		t.Fatalf("loopback permission failure: %d attempts, error %v", tries, err)
	}
}

func TestListenOptionsRejectInvalidRequestsBeforeBinding(t *testing.T) {
	wildcard := lan.Address{Prefix: netip.MustParsePrefix("0.0.0.0/0")}
	for _, tc := range []struct {
		name      string
		addresses []lan.Address
		opts      ListenOptions
	}{
		{"empty exact list", nil, ListenOptions{Exact: true}},
		{"wildcard", []lan.Address{lan.Loopback(), wildcard}, ListenOptions{Exact: true}},
		{"strict port zero", nil, ListenOptions{StrictPort: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := reservePort(tc.addresses, 0, DefaultPort, tc.opts, func(ip netip.Addr, port uint16) (*net.TCPListener, error) {
				t.Fatalf("unexpected bind to %s:%d", ip, port)
				return nil, nil
			})
			if err == nil {
				t.Fatal("invalid listen options accepted")
			}
		})
	}
}

func TestExactListenOnlyOnSelectedLANAddress(t *testing.T) {
	selected := lan.Address{Prefix: netip.MustParsePrefix("10.1.2.3/24"), Label: "selected"}
	duplicate := lan.Address{Prefix: netip.MustParsePrefix("10.1.2.3/32")}
	listen := func(ip netip.Addr, port uint16) (*net.TCPListener, error) {
		if ip != selected.Prefix.Addr() || port != 0 {
			t.Fatalf("unexpected bind to %s:%d", ip, port)
		}
		// Use a local socket so the test needs no particular LAN interface.
		return listenIPv4(lan.Loopback().Prefix.Addr(), port)
	}
	bound, err := reservePort([]lan.Address{selected, duplicate}, 0, 0, ListenOptions{Exact: true}, listen)
	if err != nil {
		t.Fatal(err)
	}
	for _, listener := range bound.listeners {
		t.Cleanup(func() { listener.Close() })
	}
	if bound.port == 0 || len(bound.listeners) != 1 || !slices.Equal(bound.addresses, []lan.Address{selected}) {
		t.Fatalf("selected LAN address bound %+v", bound)
	}
}

func TestBindFailureClosesPartialListeners(t *testing.T) {
	first := lan.Loopback()
	second := lan.Address{Prefix: netip.MustParsePrefix("10.1.2.3/24")}
	for _, tc := range []struct {
		name     string
		opts     ListenOptions
		previous uint16
		cause    error
	}{
		{"exact unavailable", ListenOptions{Exact: true}, 0, syscall.EADDRNOTAVAIL},
		{"strict conflict", ListenOptions{StrictPort: true}, DefaultPort, syscall.EADDRINUSE},
		{"exact strict conflict", ListenOptions{Exact: true, StrictPort: true}, DefaultPort, syscall.EADDRINUSE},
	} {
		t.Run(tc.name, func(t *testing.T) {
			local, err := listenIPv4(first.Prefix.Addr(), 0)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { local.Close() })
			preferred := local.Addr().(*net.TCPAddr).AddrPort().Port()
			var calls []netip.Addr
			listen := func(ip netip.Addr, port uint16) (*net.TCPListener, error) {
				calls = append(calls, ip)
				if port != preferred {
					t.Fatalf("tried port %d, want only %d", port, preferred)
				}
				if ip == first.Prefix.Addr() {
					return local, nil
				}
				return nil, tc.cause
			}
			bound, err := reservePort([]lan.Address{first, second}, preferred, tc.previous, tc.opts, listen)
			if !errors.Is(err, tc.cause) || len(bound.listeners) != 0 ||
				!slices.Equal(calls, []netip.Addr{first.Prefix.Addr(), second.Prefix.Addr()}) {
				t.Fatalf("attempts %v, bound %+v, error %v", calls, bound, err)
			}
			if err := local.Close(); !errors.Is(err, net.ErrClosed) {
				t.Fatalf("first listener still open after failure: %v", err)
			}
		})
	}
}
