package web

import (
	"bytes"
	"embed"
	"encoding/base64"
	"html/template"
	"log"
	"net/http"
	"strconv"

	"hakolink/assets"
	"hakolink/internal/buildinfo"
)

//go:embed page.html page.css size.js receive.html receive.css receive.js link-not-found.html download.html download.css group.html group.css group.js
var pageAssets embed.FS

var pageTemplates = template.Must(template.ParseFS(pageAssets, "*"))

type pageBrand struct {
	WebsiteURL string
	Logo       template.URL
	Favicon    template.URL
}

var brand = pageBrand{
	WebsiteURL: buildinfo.WebsiteURL,
	Logo:       svgDataURL(assets.LockupLightSVG),
	Favicon:    svgDataURL(assets.FaviconSVG),
}

// svgDataURL wraps bundled artwork for a page that needs no asset requests.
func svgDataURL(svg string) template.URL {
	return template.URL("data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg)))
}

func serveHTMLPage(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	var page bytes.Buffer
	if err := pageTemplates.ExecuteTemplate(&page, name, data); err != nil {
		panic(err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Length", strconv.Itoa(page.Len()))
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	if _, err := page.WriteTo(w); err != nil {
		log.Printf("发送网页失败（%v）", err)
	}
}
