package web

import (
	"net/http"
	"time"
)

// ServeReceivePage serves GET and HEAD requests for an active receiving link.
// A zero expiresAt means the link stays open until the receiver closes it.
func ServeReceivePage(w http.ResponseWriter, r *http.Request, maxBytes int64, expiresAt time.Time, uploadToken string) {
	data := struct {
		Brand         pageBrand
		MaxBytes      int64
		UploadToken   string
		ExpiresAt     string
		DeadlineLabel string
		ServerNowMS   int64
	}{Brand: brand, MaxBytes: maxBytes, UploadToken: uploadToken}
	if !expiresAt.IsZero() {
		deadline := expiresAt.UTC()
		data.ExpiresAt = deadline.Format("2006-01-02T15:04:05.000Z")
		data.DeadlineLabel = deadline.Format("15:04:05 MST")
		data.ServerNowMS = time.Now().UnixMilli()
	}
	serveHTMLPage(w, r, http.StatusOK, "receive.html", data)
}
