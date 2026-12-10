package lan

import (
	"maps"
	"testing"
)

func TestHardwarePortLabelsUseTheReportedDevice(t *testing.T) {
	const ports = `Hardware Port: USB 10/100/1000 LAN
Device: en0
Ethernet Address: 00:00:00:00:00:00

Hardware Port: Wi-Fi
Device: en6

Hardware Port: Thunderbolt Bridge
Device: bridge0

Hardware Port: Ethernet Adapter (en10)
Device: en10

Hardware Port: AirPort
Device: en3

Hardware Port: Virtual Ethernet
Device: tap0

Hardware Port: Incomplete

Device: skip0
`
	want := map[string]string{
		"en0": "有线网络", "en6": "Wi-Fi", "bridge0": "Thunderbolt Bridge",
		"en10": "有线网络", "en3": "Wi-Fi", "tap0": "Virtual Ethernet",
	}
	if got := parseHardwarePorts(ports); !maps.Equal(got, want) {
		t.Errorf("parseHardwarePorts() = %v; want %v", got, want)
	}
}
