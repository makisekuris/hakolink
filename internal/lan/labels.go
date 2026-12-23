package lan

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func hardwarePortLabels() map[string]string {
	if runtime.GOOS != "darwin" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/sbin/networksetup", "-listallhardwareports")
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	cmd.WaitDelay = 100 * time.Millisecond
	out, err := cmd.Output()
	if err != nil {
		return nil // Hardware port names are optional.
	}
	return parseHardwarePorts(string(out))
}

func parseHardwarePorts(output string) map[string]string {
	labels := make(map[string]string)
	var port string
	for line := range strings.SplitSeq(output, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), ":")
		value = strings.TrimSpace(value)
		switch key {
		case "Hardware Port":
			port = value
		case "Device":
			if port != "" && value != "" {
				labels[value] = hardwarePortLabel(port)
			}
			port = ""
		case "":
			port = ""
		}
	}
	return labels
}

// WiredLabel identifies the common label for the operating system's Ethernet adapters.
const WiredLabel = "有线网络"

func hardwarePortLabel(port string) string {
	switch {
	case port == "Wi-Fi", port == "AirPort":
		return "Wi-Fi"
	case port == "Ethernet", port == "USB Ethernet", port == "Thunderbolt Ethernet",
		port == "USB 10/100/1000 LAN", strings.HasPrefix(port, "Ethernet Adapter ("):
		return WiredLabel
	default:
		return port
	}
}
