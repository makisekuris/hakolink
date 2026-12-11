package web

import "net/http"

// LinkKind identifies the type of link a visitor tried to open.
type LinkKind uint8

const (
	ReceiveLink LinkKind = iota
	DownloadLink
)

// ServeLinkNotFoundPage serves the HTML response for an unavailable share link.
func ServeLinkNotFoundPage(w http.ResponseWriter, r *http.Request, kind LinkKind) {
	data := struct {
		Brand         pageBrand
		Title         string
		Contact       string
		CaseSensitive bool
	}{Brand: brand}
	switch kind {
	case ReceiveLink:
		data.Title = "上传链接不可用"
		data.Contact = "接收方"
		data.CaseSensitive = true
	case DownloadLink:
		data.Title = "下载链接不可用"
		data.Contact = "分享者"
	default:
		panic("unknown link kind")
	}
	serveHTMLPage(w, r, http.StatusNotFound, "link-not-found.html", data)
}
