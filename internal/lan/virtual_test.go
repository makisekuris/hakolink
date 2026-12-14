package lan

import (
	"net"
	"testing"
)

func TestAddressIsLikelyVirtualByInterface(t *testing.T) {
	tests := []struct {
		name         string
		pointToPoint bool
		want         bool
	}{
		{name: "utun2", want: true},
		{name: "UTUN2", want: true},
		{name: "bridge0", want: true},
		{name: "docker0", want: true},
		{name: "veth9a8b", want: true},
		{name: "br-0123456789ab", want: true},
		{name: "vmnet8", want: true},
		{name: "VBOXNET0", want: true},
		{name: "vEthernet (WSL)", want: true},
		{name: "VMware Network Adapter VMnet8", want: true},
		{name: "vmenet3", want: true},
		{name: "wsl0", want: true},
		{name: "tun0", want: true},
		{name: "tap0", want: true},
		{name: "ppp0", want: true},
		{name: "wg0", want: true},
		{name: "private0", pointToPoint: true, want: true},
		{name: "en0", want: false},
		{name: "eth0", want: false},
		{name: "br-not-a-hash", want: false},
		{name: "vmnet", want: false},
		{name: "veth", want: false},
		{name: "ap0", want: false},
		{name: "wlan0", want: false},
		{name: "enp0s3", want: false},
		{name: "Wi-Fi 2", want: false},
		{name: "Ethernet 4", want: false},
		{name: "Tundra", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			address := Address{Interface: test.name, PointToPoint: test.pointToPoint}
			if got := address.IsLikelyVirtual(); got != test.want {
				t.Fatalf("IsLikelyVirtual() = %v; want %v", got, test.want)
			}
		})
	}
}

func TestAddressIsLikelyVirtualByLabel(t *testing.T) {
	tests := []struct {
		label string
		want  bool
	}{
		{label: "Virtual Ethernet", want: true},
		{label: "vEthernet (WSL)", want: true},
		{label: "VirtualBox Host-Only Ethernet Adapter", want: true},
		{label: "VMware Network Adapter VMnet8", want: true},
		{label: "Hyper-V Virtual Ethernet Adapter", want: true},
		{label: "Thunderbolt Bridge", want: true},
		{label: "Office VPN", want: true},
		{label: "Wi-Fi", want: false},
		{label: "Ethernet", want: false},
		{label: "Office network", want: false},
	}
	for _, test := range tests {
		t.Run(test.label, func(t *testing.T) {
			address := Address{Interface: "en0", Label: test.label}
			if got := address.IsLikelyVirtual(); got != test.want {
				t.Fatalf("IsLikelyVirtual() = %v; want %v", got, test.want)
			}
		})
	}

	if got := Loopback().IsLikelyVirtual(); got {
		t.Fatal("Loopback().IsLikelyVirtual() = true; want false")
	}
}

func TestDiscoverPrefersNonVirtualMetadataForDuplicateAddress(t *testing.T) {
	interfaces := []net.Interface{
		{Name: "docker0", Flags: net.FlagUp},
		{Name: "en0", Flags: net.FlagUp},
	}
	lookup := func(iface *net.Interface) ([]net.Addr, error) {
		return []net.Addr{assignedCIDR("192.168.1.7/24")}, nil
	}

	addresses, err := discover(interfaces, lookup, map[string]string{"en0": "Wi-Fi"})
	if err != nil {
		t.Fatal(err)
	}
	if len(addresses) != 2 {
		t.Fatalf("discover() returned %v; want one LAN address and loopback", addresses)
	}
	if got := addresses[0]; got.Interface != "en0" || got.Label != "Wi-Fi" || got.PointToPoint {
		t.Fatalf("preferred address = %+v; want the non-virtual en0 metadata", got)
	}
}
