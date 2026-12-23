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

type PortConflictError struct{ Err error }

func (e PortConflictError) Error() string {
	return fmt.Sprintf("无法为所有监听地址分配同一端口：%v", e.Err)
}
func (e PortConflictError) Unwrap() error { return e.Err }

type portListeners struct {
	port      uint16
	listeners []*net.TCPListener
	addresses []lan.Address
	failures  []error
}

type listenFunc func(netip.Addr, uint16) (*net.TCPListener, error)

func reservePort(candidates []lan.Address, preferred, previous uint16, listen listenFunc) (portListeners, error) {
	// Try the published port before falling back to the preference and then
	// to an OS-assigned port. Either fixed port may be absent.
	var attempts []uint16
	if previous != 0 && previous != preferred {
		attempts = append(attempts, previous)
	}
	if preferred != 0 {
		attempts = append(attempts, preferred)
	}
	attempts = append(attempts, make([]uint16, maxDynamicPortAttempts)...)
	var lastConflict error
	for _, port := range attempts {
		bound, err := bindPort(candidates, port, listen)
		if err == nil {
			return bound, nil
		}
		var closeErr error
		for _, listener := range bound.listeners {
			closeErr = errors.Join(closeErr, listener.Close())
		}
		if closeErr != nil || !portInUse(err) {
			return portListeners{}, errors.Join(err, closeErr)
		}
		lastConflict = err
	}
	return portListeners{}, PortConflictError{lastConflict}
}

// The loopback socket reserves the port while the other interfaces bind. The
// caller owns every opened listener, including partial results after a conflict.
func bindPort(candidates []lan.Address, port uint16, listen listenFunc) (portListeners, error) {
	loopback := lan.Loopback()
	local, err := listen(loopback.Prefix.Addr(), port)
	if err != nil {
		return portListeners{}, err
	}
	bound := portListeners{
		port:      local.Addr().(*net.TCPAddr).AddrPort().Port(),
		listeners: []*net.TCPListener{local},
	}
	for _, address := range candidates {
		listener, err := listen(address.Prefix.Addr(), bound.port)
		if err != nil {
			if portInUse(err) {
				return bound, err
			}
			bound.failures = append(bound.failures, err)
			continue
		}
		bound.listeners = append(bound.listeners, listener)
		bound.addresses = append(bound.addresses, address)
	}
	bound.addresses = append(bound.addresses, loopback)
	return bound, nil
}

func portInUse(err error) bool {
	// Winsock reports WSAEADDRINUSE. Go's syscall.EADDRINUSE is synthetic on Windows.
	const wsaeaddrinuse syscall.Errno = 10048
	return errors.Is(err, syscall.EADDRINUSE) || (runtime.GOOS == "windows" && errors.Is(err, wsaeaddrinuse))
}
