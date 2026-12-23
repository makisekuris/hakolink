package share

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"syscall"

	"hakolink/internal/lan"
)

// DefaultPort is the preferred HTTP port for the sharing service.
const DefaultPort uint16 = 7355

const maxDynamicPortAttempts = 8

// ListenOptions controls address and port selection. The zero value uses
// the desktop defaults.
type ListenOptions struct {
	// Exact requires every supplied address and adds no implicit loopback.
	Exact bool
	// StrictPort requires the specified nonzero port, even on restart.
	StrictPort bool
}

type portListeners struct {
	port      uint16
	listeners []*net.TCPListener
	addresses []lan.Address
	failures  []error
}

type listenFunc func(netip.Addr, uint16) (*net.TCPListener, error)

func listenIPv4(ip netip.Addr, port uint16) (*net.TCPListener, error) {
	return net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(netip.AddrPortFrom(ip, port)))
}

func listenAddresses(addresses []lan.Address, exact bool) ([]lan.Address, error) {
	if !exact {
		// Reserve the port on loopback first, even if discovery omitted it.
		addresses = append([]lan.Address{lan.Loopback()}, addresses...)
	} else if len(addresses) == 0 {
		return nil, errors.New("请指定至少一个监听地址")
	}
	seen := make(map[netip.Addr]bool)
	var candidates []lan.Address
	for _, address := range addresses {
		ip := address.Prefix.Addr()
		if !address.Prefix.IsValid() || !lan.CanListen(ip) {
			return nil, fmt.Errorf("需要局域网或回环 IPv4 地址，收到 %v", address.Prefix)
		}
		if !seen[ip] {
			seen[ip] = true
			candidates = append(candidates, address)
		}
	}
	return candidates, nil
}

func portAttempts(preferred, previous uint16, strict bool) ([]uint16, error) {
	if strict {
		if preferred == 0 {
			return nil, errors.New("固定监听端口必须在 1 到 65535 之间")
		}
		return []uint16{preferred}, nil
	}
	// Try the published port before falling back to the preference and then
	// to an OS-assigned port. Either fixed port may be absent.
	var attempts []uint16
	if previous != 0 && previous != preferred {
		attempts = append(attempts, previous)
	}
	if preferred != 0 {
		attempts = append(attempts, preferred)
	}
	return append(attempts, make([]uint16, maxDynamicPortAttempts)...), nil
}

func reservePort(addresses []lan.Address, preferred, previous uint16, opts ListenOptions, listen listenFunc) (portListeners, error) {
	candidates, err := listenAddresses(addresses, opts.Exact)
	if err != nil {
		return portListeners{}, err
	}
	attempts, err := portAttempts(preferred, previous, opts.StrictPort)
	if err != nil {
		return portListeners{}, err
	}
	var lastConflict error
	for _, port := range attempts {
		bound, err := bindPort(candidates, port, opts.Exact, listen)
		if err == nil {
			return bound, nil
		}
		var closeErr error
		for _, listener := range bound.listeners {
			closeErr = errors.Join(closeErr, listener.Close())
		}
		if closeErr != nil || opts.StrictPort || !portInUse(err) {
			return portListeners{}, errors.Join(err, closeErr)
		}
		lastConflict = err
	}
	return portListeners{}, fmt.Errorf("无法为所有监听地址分配同一端口：%w", lastConflict)
}

// The first socket reserves the port for all other addresses. The caller
// owns every opened listener, including partial results after a failure.
func bindPort(candidates []lan.Address, port uint16, exact bool, listen listenFunc) (portListeners, error) {
	bound := portListeners{port: port}
	for i, address := range candidates {
		listener, err := listen(address.Prefix.Addr(), bound.port)
		if err != nil {
			if i == 0 || exact || portInUse(err) {
				return bound, err
			}
			bound.failures = append(bound.failures, err)
			continue
		}
		bound.listeners = append(bound.listeners, listener)
		if i == 0 {
			bound.port = listener.Addr().(*net.TCPAddr).AddrPort().Port()
			if !exact {
				continue // Display the implicit loopback address last.
			}
		}
		bound.addresses = append(bound.addresses, address)
	}
	if !exact {
		bound.addresses = append(bound.addresses, candidates[0])
	}
	return bound, nil
}

func portInUse(err error) bool {
	// Winsock reports WSAEADDRINUSE. Go's syscall.EADDRINUSE is synthetic on Windows.
	const wsaeaddrinuse syscall.Errno = 10048
	return errors.Is(err, syscall.EADDRINUSE) || (runtime.GOOS == "windows" && errors.Is(err, wsaeaddrinuse))
}
