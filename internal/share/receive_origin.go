package share

import (
	"crypto/subtle"
	"net"
	"net/http"
	"net/url"
)

const uploadTokenHeader = "HakoLink-Upload-Token"

var uploadOrigins = http.NewCrossOriginProtection()

// A forwarded page can have a different origin from the listening socket.
// Require its session token as well as the browser's same-origin check.
// Neither Host nor forwarding headers alone authorize an external origin.
func (session *receiveSession) acceptsUploadOrigin(r *http.Request) bool {
	if len(r.Header.Values("Origin")) > 1 || len(r.Header.Values(uploadTokenHeader)) > 1 ||
		len(r.Header.Values("Sec-Fetch-Site")) > 1 || uploadOrigins.Check(r) != nil {
		return false
	}
	token := r.Header.Get(uploadTokenHeader)
	if token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(session.uploadToken)) != 1 {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	if token == "" {
		// Preserve direct uploads from clients that predate the page token.
		local, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
		return ok && origin == endpointURL(local.AddrPort(), "")
	}
	// Fetch metadata takes precedence over Origin in CrossOriginProtection.
	// Still reject opaque origins and values other than a serialized HTTP origin.
	u, err := url.Parse(origin)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") &&
		u.Hostname() != "" && origin == u.Scheme+"://"+u.Host
}
