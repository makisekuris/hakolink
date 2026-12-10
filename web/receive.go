package web

import (
	"bytes"
	"embed"
	"encoding/base64"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"time"

	"lanshare/assets"
)

//go:embed receive.html receive.css receive.js
var receiveAssets embed.FS

var (
	receivePage     = template.Must(template.ParseFS(receiveAssets, "receive.html", "receive.css", "receive.js"))
	receiveWordmark = svgDataURL(assets.WordmarkSVG)
	receiveFavicon  = svgDataURL(assets.FaviconSVG)
)

// svgDataURL wraps bundled artwork for a page that needs no asset requests.
func svgDataURL(svg string) template.URL {
	return template.URL("data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg)))
}

// ServeReceivePage serves GET and HEAD requests for an active receiving link.
// A zero expiresAt means the link stays open until the receiver closes it.
func ServeReceivePage(w http.ResponseWriter, r *http.Request, maxBytes int64, expiresAt time.Time) {
	data := struct {
		MaxBytes      int64
		ExpiresAt     string
		DeadlineLabel string
		ServerNowMS   int64
		Wordmark      template.URL
		Favicon       template.URL
	}{MaxBytes: maxBytes, Wordmark: receiveWordmark, Favicon: receiveFavicon}
	if !expiresAt.IsZero() {
		deadline := expiresAt.UTC()
		data.ExpiresAt = deadline.Format("2006-01-02T15:04:05.000Z")
		data.DeadlineLabel = deadline.Format("15:04:05 MST")
		data.ServerNowMS = time.Now().UnixMilli()
	}
	var page bytes.Buffer
	if err := receivePage.Execute(&page, data); err != nil {
		panic(err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Length", strconv.Itoa(page.Len()))
	if r.Method == http.MethodHead {
		return
	}
	if _, err := page.WriteTo(w); err != nil {
		log.Printf("发送上传页面失败（%v）", err)
	}
}
