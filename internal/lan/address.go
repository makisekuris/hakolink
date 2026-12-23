// Package lan discovers the IPv4 addresses available for local sharing.
package lan

import (
	"cmp"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
)

type Address struct {
	Prefix       netip.Prefix // Host address with the interface's prefix length.
	Interface    string       // OS device name, empty for the synthetic loopback.
	Label        string       // Display name, or the device name when unknown.
	PointToPoint bool         // Whether the operating system marked Interface point-to-point.
}

var loopbackPrefix = netip.MustParsePrefix("127.0.0.1/8")

// DisplayName includes the device name when the network has a separate label.
func (a Address) DisplayName() string {
	if a.Label != "" && a.Interface != "" && a.Label != a.Interface {
		return a.Label + " · " + a.Interface
	}
	return cmp.Or(a.Label, a.Interface)
}

func Loopback() Address {
	return Address{Prefix: loopbackPrefix, Label: "仅本机"}
}

// InterfaceError identifies the device whose addresses could not be read.
// An empty name means the list of devices itself was unavailable.
type InterfaceError struct {
	Name string
	Err  error
}

func (e InterfaceError) Error() string {
	if e.Name == "" {
		return fmt.Sprintf("读取网络接口: %v", e.Err)
	}
	return fmt.Sprintf("读取网络接口 %s: %v", e.Name, e.Err)
}

func (e InterfaceError) Unwrap() error { return e.Err }

// Discover returns each distinct private IPv4 address on an active interface,
// followed by Loopback. If an interface cannot be read, the other addresses
// remain usable and the error identifies the failed lookup.
func Discover() ([]Address, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return []Address{Loopback()}, InterfaceError{Err: err}
	}
	return discover(interfaces, (*net.Interface).Addrs, hardwarePortLabels())
}

func discover(interfaces []net.Interface, addrs func(*net.Interface) ([]net.Addr, error), labels map[string]string) ([]Address, error) {
	var addresses []Address
	var failures []error
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		assigned, err := addrs(&iface)
		if err != nil {
			failures = append(failures, InterfaceError{Name: iface.Name, Err: err})
		}
		label := cmp.Or(labels[iface.Name], iface.Name)
		for _, addr := range assigned {
			if prefix, ok := privatePrefix(addr); ok {
				addresses = append(addresses, Address{
					Prefix: prefix, Interface: iface.Name, Label: label,
					PointToPoint: iface.Flags&net.FlagPointToPoint != 0,
				})
			}
		}
	}

	// A host IP can only be bound once. Prefer the LAN interface's label
	// and subnet if a virtual adapter also reports that IP.
	slices.SortFunc(addresses, func(a, b Address) int {
		if result := a.Prefix.Addr().Compare(b.Prefix.Addr()); result != 0 {
			return result
		}
		if virtual := a.IsLikelyVirtual(); virtual != b.IsLikelyVirtual() {
			if virtual {
				return 1
			}
			return -1
		}
		return cmp.Or(
			cmp.Compare(a.Interface, b.Interface),
			cmp.Compare(b.Prefix.Bits(), a.Prefix.Bits()),
		)
	})
	addresses = slices.CompactFunc(addresses, func(a, b Address) bool {
		return a.Prefix.Addr() == b.Prefix.Addr()
	})
	return append(addresses, Loopback()), errors.Join(failures...)
}

func privatePrefix(addr net.Addr) (netip.Prefix, bool) {
	var ip net.IP
	bits := 32
	switch addr := addr.(type) {
	case *net.IPNet:
		var width int
		bits, width = addr.Mask.Size()
		if width != 32 {
			return netip.Prefix{}, false
		}
		ip = addr.IP
	case *net.IPAddr:
		// Without a subnet mask only the host itself is known to match.
		ip = addr.IP
	default:
		return netip.Prefix{}, false
	}
	host, ok := netip.AddrFromSlice(ip.To4())
	if !ok || !host.IsPrivate() {
		return netip.Prefix{}, false
	}
	return netip.PrefixFrom(host, bits), true
}
