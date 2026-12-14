package networkview

import (
	"net/netip"
	"slices"
	"testing"

	"hakolink/internal/lan"
	"hakolink/internal/share"
)

func TestAddressAndLinkGroups(t *testing.T) {
	wifi := lan.Address{Interface: "en0", Prefix: netip.MustParsePrefix("192.168.1.2/24")}
	vpn := lan.Address{Interface: "utun2", Prefix: netip.MustParsePrefix("10.0.0.2/32")}
	local := lan.Loopback()
	for _, tc := range []struct {
		name                  string
		visibility            Visibility
		bound, primary, other []lan.Address
	}{
		{"offline", nil, nil, nil, nil},
		{"loopback", nil, []lan.Address{local}, []lan.Address{local}, nil},
		{"only tunnel", nil, []lan.Address{vpn, local}, []lan.Address{local}, []lan.Address{vpn}},
		{"automatic", nil, []lan.Address{vpn, wifi, local}, []lan.Address{wifi}, []lan.Address{vpn, local}},
		{"custom", Visibility{"en0": false, "utun2": true}, []lan.Address{vpn, wifi, local}, []lan.Address{vpn}, []lan.Address{wifi, local}},
		{"all folded", Visibility{"en0": false}, []lan.Address{wifi, local}, []lan.Address{local}, []lan.Address{wifi}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			links := func(addresses []lan.Address) []share.Link {
				var result []share.Link
				for _, address := range addresses {
					result = append(result, share.Link{Network: address, URL: "http://" + address.Prefix.Addr().String() + "/s/test"})
				}
				return result
			}
			all := links(tc.bound)
			primary, other := GroupAddresses(tc.bound, tc.visibility)
			top, rest := GroupLinks(all, tc.visibility)
			if !slices.Equal(primary, tc.primary) || !slices.Equal(other, tc.other) ||
				!slices.Equal(top, links(tc.primary)) || !slices.Equal(rest, links(tc.other)) {
				t.Fatalf("addresses %v / %v, links %v / %v", primary, other, top, rest)
			}
		})
	}
}

func TestVisibilityAppliesToTheInterface(t *testing.T) {
	visibility := Visibility{}
	first := lan.Address{Interface: "en0", Prefix: netip.MustParsePrefix("192.168.1.2/24")}
	second := lan.Address{Interface: "en0", Prefix: netip.MustParsePrefix("10.1.2.3/16")}
	visibility.Set(first, false)
	visibility.Set(lan.Loopback(), true)
	if visibility.Visible(second) || !visibility.Visible(lan.Loopback()) {
		t.Fatalf("overrides did not apply to the device and loopback: %v", visibility)
	}
	visibility.Set(second, true)
	visibility.Set(lan.Loopback(), false)
	if len(visibility) != 0 {
		t.Fatalf("restoring the defaults left overrides %v", visibility)
	}
}
