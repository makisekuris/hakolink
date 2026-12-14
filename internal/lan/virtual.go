package lan

import (
	"regexp"
	"strings"
)

// Match numbered devices, generated bridge names and common adapter labels.
// Device names can also be friendly names on Windows.
var virtualName = regexp.MustCompile(
	`(?i)^(?:utun|tun|tap|ppp|wg|ipsec|bridge|br|docker|podman|vmnet|vmenet|vboxnet|virbr|lxcbr|cni|tailscale|wsl)[0-9]+$` +
		`|^(?:veth[[:alnum:]_.-]+|br-[0-9a-f]{6,64}|vEthernet \(.+\))$` +
		`|^(?:virtual ethernet|virtual bridge|thunderbolt bridge|virtualbox host-only|vmware network adapter|hyper-v virtual ethernet|tap-windows)\b` +
		`|(?:^|[\s(/_-])(?:vpn|openvpn|wireguard|wintun|wsl|docker|podman|tailscale|zerotier)(?:$|[\s)/_-])`)

// IsLikelyVirtual is a display hint. All eligible addresses remain bindable.
func (a Address) IsLikelyVirtual() bool {
	return a.PointToPoint || virtualName.MatchString(strings.TrimSpace(a.Interface)) ||
		(a.Label != a.Interface && virtualName.MatchString(strings.TrimSpace(a.Label)))
}
