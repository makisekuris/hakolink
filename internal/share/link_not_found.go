package share

import (
	"mime"
	"net/http"
	"strconv"

	"hakolink/web"
)

func serveLinkNotFound(w http.ResponseWriter, r *http.Request, kind web.LinkKind) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		w.Header().Add("Vary", "Accept")
		if acceptsHTML(r.Header.Values("Accept")) {
			web.ServeLinkNotFoundPage(w, r, kind)
			return
		}
	}
	message := "404 page not found"
	if kind == web.ReceiveLink {
		message = http.StatusText(http.StatusNotFound)
	}
	if r.Method == http.MethodHead {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(message)+1))
		w.WriteHeader(http.StatusNotFound)
		return
	}
	http.Error(w, message, http.StatusNotFound)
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
