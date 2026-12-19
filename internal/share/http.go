package share

import (
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
)

const (
	downloadPrefix = "/s/"
	groupPrefix    = "/g/"
	receivePrefix  = "/r/"
)

func (s *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	// Match the published path exactly, without decoding or cleaning the key.
	path := r.URL.EscapedPath()
	if id, ok := strings.CutPrefix(path, downloadPrefix); ok {
		s.serveDownload(w, r, id)
	} else if key, ok := strings.CutPrefix(path, groupPrefix); ok {
		s.serveGroup(w, r, key)
	} else if strings.HasPrefix(path, receivePrefix) {
		s.serveReceive(w, r, path)
	} else {
		http.NotFound(w, r)
	}
}

// Transfer history and receive rate limits use the socket peer, even behind a proxy.
func peerIP(r *http.Request) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

func setPrivateLinkHeaders(h http.Header) {
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
}

// Browsers must explicitly accept HTML; wildcard and missing Accept headers
// retain the plain response used by command-line clients.
func acceptsHTML(values []string) bool {
	for _, value := range values {
		start, quoted, escaped := 0, false, false
		for i := 0; i <= len(value); i++ {
			if i < len(value) {
				if escaped {
					escaped = false
					continue
				}
				if quoted && value[i] == '\\' {
					escaped = true
					continue
				}
				if value[i] == '"' {
					quoted = !quoted
				}
				if quoted || value[i] != ',' {
					continue
				}
			}
			mediaType, params, err := mime.ParseMediaType(value[start:i])
			start = i + 1
			if err != nil || mediaType != "text/html" {
				continue
			}
			if quality, ok := params["q"]; ok {
				q, err := strconv.ParseFloat(quality, 64)
				if err != nil || !(q > 0 && q <= 1) {
					continue
				}
			}
			return true
		}
	}
	return false
}
