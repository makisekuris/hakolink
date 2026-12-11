package web

import (
	"net/http"

	"hakolink/internal/transferfmt"
)

// ServeDownloadPage shows the shared file and lets the browser start its download.
func ServeDownloadPage(w http.ResponseWriter, r *http.Request, name string, size int64) {
	data := struct {
		Brand pageBrand
		Name  string
		Size  string
	}{Brand: brand, Name: name, Size: transferfmt.Bytes(float64(size))}
	serveHTMLPage(w, r, http.StatusOK, "download.html", data)
}
