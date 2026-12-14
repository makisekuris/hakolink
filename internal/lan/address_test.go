package lan

import (
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
)

func assignedCIDR(raw string) *net.IPNet {
	p := netip.MustParsePrefix(raw)
	return &net.IPNet{IP: p.Addr().AsSlice(), Mask: net.CIDRMask(p.Bits(), p.Addr().BitLen())}
}

func TestDiscoverActivePrivateIPv4s(t *testing.T) {
	interfaces := []net.Interface{
		{Name: "utun8", Flags: net.FlagUp | net.FlagPointToPoint},
		{Name: "down"},
		{Name: "lo0", Flags: net.FlagUp | net.FlagLoopback},
		{Name: "en7", Flags: net.FlagUp},
		{Name: "en0", Flags: net.FlagUp},
	}
	assigned := map[string][]net.Addr{
		"en0": {
			assignedCIDR("192.168.17.55/22"), assignedCIDR("8.8.8.8/24"),
			assignedCIDR("169.254.1.5/16"), assignedCIDR("fd00::1/64"),
			assignedCIDR("0.0.0.0/0"), assignedCIDR("::/0"), assignedCIDR("127.0.0.2/8"),
		},
		"en7":   {assignedCIDR("172.17.4.15/26"), assignedCIDR("192.168.17.55/24")},
		"utun8": {&net.IPAddr{IP: net.IPv4(10, 4, 0, 1)}},
	}
	labels := map[string]string{"en0": "Wi-Fi", "en7": "有线网络"}
	want := []Address{
		{Prefix: netip.MustParsePrefix("10.4.0.1/32"), Interface: "utun8", Label: "utun8", PointToPoint: true},
		{Prefix: netip.MustParsePrefix("172.17.4.15/26"), Interface: "en7", Label: "有线网络"},
		{Prefix: netip.MustParsePrefix("192.168.17.55/22"), Interface: "en0", Label: "Wi-Fi"},
		{Prefix: netip.MustParsePrefix("127.0.0.1/8"), Label: "仅本机"},
	}
	lookup := func(iface *net.Interface) ([]net.Addr, error) {
		addrs, ok := assigned[iface.Name]
		if !ok {
			t.Fatalf("unexpected address lookup for %q", iface.Name)
		}
		return addrs, nil
	}
	for range 2 {
		got, err := discover(interfaces, lookup, labels)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("discover() = %v, %v; want %v", got, err, want)
		}
		slices.Reverse(interfaces)
	}
}

func TestDiscoverPreservesAvailableAddressesOnFailure(t *testing.T) {
	failure := errors.New("interface disappeared")
	interfaces := []net.Interface{{Name: "gone", Flags: net.FlagUp}, {Name: "eth0", Flags: net.FlagUp}}
	lookup := func(iface *net.Interface) ([]net.Addr, error) {
		if iface.Name == "gone" {
			return nil, failure
		}
		return []net.Addr{assignedCIDR("10.2.3.4/13")}, nil
	}
	for _, available := range [][]net.Interface{interfaces, interfaces[:1]} {
		got, err := discover(available, lookup, nil)
		if !errors.Is(err, failure) || !strings.Contains(err.Error(), "gone") {
			t.Fatalf("expected the device name and original error, got %v", err)
		}
		want := []Address{Loopback()}
		if len(available) == 2 {
			want = append([]Address{{Prefix: netip.MustParsePrefix("10.2.3.4/13"), Interface: "eth0", Label: "eth0"}}, want...)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("available addresses = %v; want %v", got, want)
		}
	}
}

func TestDiscoverLocalInterfaces(t *testing.T) {
	addresses, err := Discover()
	if err != nil {
		t.Log(err)
	}
	if len(addresses) == 0 || addresses[len(addresses)-1] != Loopback() {
		t.Fatalf("expected a final loopback address, got %v", addresses)
	}
	for _, address := range addresses[:len(addresses)-1] {
		ip := address.Prefix.Addr()
		if !address.Prefix.IsValid() || !ip.Is4() || !ip.IsPrivate() || address.Interface == "" || address.Label == "" {
			t.Fatalf("invalid LAN address: %+v", address)
		}
		t.Logf("%s (%s) %s", address.Interface, address.Label, address.Prefix)
	}
}
