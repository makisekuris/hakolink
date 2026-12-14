// Package networkview groups bound addresses and their links for display.
package networkview

import (
	"slices"

	"hakolink/internal/lan"
	"hakolink/internal/share"
)

// Visibility stores overrides by OS interface name so they survive
// address changes. The built-in loopback has no device name and uses its IP.
type Visibility map[string]bool

func networkKey(a lan.Address) string {
	if a.Interface == "" {
		return a.Prefix.Addr().String()
	}
	return a.Interface
}

func defaultVisible(a lan.Address) bool {
	return !a.Prefix.Addr().IsLoopback() && !a.IsLikelyVirtual()
}

func (v Visibility) Visible(a lan.Address) bool {
	if show, ok := v[networkKey(a)]; ok {
		return show
	}
	return defaultVisible(a)
}

func (v Visibility) Set(a lan.Address, show bool) {
	if show == defaultVisible(a) {
		delete(v, networkKey(a))
	} else {
		v[networkKey(a)] = show
	}
}

func GroupAddresses(addresses []lan.Address, visibility Visibility) (primary, other []lan.Address) {
	return groupNetworks(addresses, visibility, func(a lan.Address) lan.Address { return a })
}

func GroupLinks(links []share.Link, visibility Visibility) (primary, other []share.Link) {
	return groupNetworks(links, visibility, func(l share.Link) lan.Address { return l.Network })
}

// Group only after binding. If every preferred interface is unavailable or
// hidden, keep the local address visible without promoting a hidden network.
func groupNetworks[T any](items []T, visibility Visibility, address func(T) lan.Address) (primary, other []T) {
	for _, item := range items {
		if visibility.Visible(address(item)) {
			primary = append(primary, item)
		} else {
			other = append(other, item)
		}
	}
	if len(primary) == 0 {
		if i := slices.IndexFunc(other, func(item T) bool { return address(item).Prefix.Addr().IsLoopback() }); i >= 0 {
			primary = append(primary, other[i])
			other = slices.Delete(other, i, i+1)
		}
	}
	return primary, other
}
