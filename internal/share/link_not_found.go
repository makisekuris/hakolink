package share

import (
	"net/http"
	"strconv"

	"hakolink/web"
)

func serveLinkNotFound(w http.ResponseWriter, r *http.Request, kind web.LinkKind) {
	setPrivateLinkHeaders(w.Header())
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		w.Header().Set("Vary", "Accept")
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
