package web

import (
	"encoding/base64"
	"html"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"hakolink/assets"
)

func TestReceivePage(t *testing.T) {
	const path = "/r/private-session-key"
	const maxBytes = 12345
	const uploadToken = `test-token"<&`
	expiresAt := time.Date(2026, 12, 9, 0, 4, 26, 731000000, time.FixedZone("UTC+8", 8*3600))
	get := httptest.NewRecorder()
	ServeReceivePage(get, httptest.NewRequest(http.MethodGet, path, nil), maxBytes, expiresAt, uploadToken)
	body := get.Body.String()
	if !strings.Contains(body, "<title>上传文件 · HakoLink</title>") || !strings.Contains(body, "<h1>上传文件</h1>") {
		t.Error("GET must identify HakoLink in the page title and retain the upload heading")
	}
	if !strings.Contains(body, `data-max-bytes="12345"`) || !strings.Contains(body, "<style>") || !strings.Contains(body, "<script>") {
		t.Error("GET must include the configured limit, upload script, and styles")
	}
	if !strings.Contains(body, `id="upload-stats" hidden`) ||
		!strings.Contains(body, `<dt>上传速度</dt><dd id="upload-speed">`) ||
		!strings.Contains(body, `<dt>预计剩余</dt><dd id="upload-eta">`) {
		t.Error("GET must include initially hidden, labeled upload speed and remaining time")
	}
	if strings.Contains(body, "private-session-key") {
		t.Error("GET copied the receiving key into the document")
	}
	if !strings.Contains(body, `data-upload-token="`+html.EscapeString(uploadToken)+`"`) || strings.Count(body, "test-token") != 1 {
		t.Error("GET must include the escaped upload token only in the form attribute")
	}
	if !strings.Contains(body, `datetime="2026-12-08T16:04:26.731Z"`) || !strings.Contains(body, ">16:04:26 UTC</time>") {
		t.Error("GET must render the session deadline as an absolute instant and a readable UTC fallback")
	}
	markup := html.UnescapeString(body)
	favicon := base64.StdEncoding.EncodeToString([]byte(assets.FaviconSVG))
	if !strings.Contains(markup, `<link rel="icon" type="image/svg+xml" href="data:image/svg+xml;base64,`+favicon+`">`) {
		t.Error("GET must include the embedded HakoLink favicon")
	}
	logo := base64.StdEncoding.EncodeToString([]byte(assets.LockupLightSVG))
	if !strings.Contains(markup, `<span lang="en">Powered by</span>`) {
		t.Error("GET must render the Powered by label")
	}
	_, link, found := strings.Cut(markup, `href="https://github.com/makisekuris/hakolink" target="_blank" rel="noreferrer"`)
	link, _, closed := strings.Cut(link, `</a>`)
	if !found || !closed || !strings.Contains(link, `aria-label="Open the HakoLink github repo"`) ||
		!strings.Contains(link, `src="data:image/svg+xml;base64,`+logo+`" alt="HakoLink"`) {
		t.Error("GET must wrap the embedded HakoLink logo in a labeled GitHub link that opens in a new tab without a referrer")
	}

	head := httptest.NewRecorder()
	ServeReceivePage(head, httptest.NewRequest(http.MethodHead, path, nil), maxBytes, expiresAt, uploadToken)
	if head.Body.Len() != 0 {
		t.Error("HEAD returned a response body")
	}
	for method, response := range map[string]*httptest.ResponseRecorder{"GET": get, "HEAD": head} {
		if response.Code != http.StatusOK {
			t.Errorf("%s status = %d", method, response.Code)
		}
		for header, want := range map[string]string{
			"Content-Type":    "text/html; charset=utf-8",
			"Content-Length":  strconv.Itoa(len(body)),
			"Cache-Control":   "no-store",
			"Referrer-Policy": "no-referrer",
		} {
			if got := response.Result().Header.Get(header); got != want {
				t.Errorf("%s %s = %q, want %q", method, header, got, want)
			}
		}
	}
}

func TestReceivePageWithoutExpiry(t *testing.T) {
	const path = "/r/private-session-key"
	get := httptest.NewRecorder()
	ServeReceivePage(get, httptest.NewRequest(http.MethodGet, path, nil), 1<<20, time.Time{}, "unexpiring-token")
	page := get.Body.String()
	if !strings.Contains(page, `id="upload-deadline">链接不会自动失效`) ||
		!strings.Contains(page, `data-upload-token="unexpiring-token"`) ||
		!strings.Contains(page, `data-max-bytes="1048576"`) {
		t.Error("GET must include the no-expiry status, upload token and configured file size limit")
	}
	if strings.Contains(page, `id="expires-at"`) || strings.Contains(page, `id="countdown"`) ||
		strings.Contains(page, `data-server-now-ms=`) {
		t.Error("GET must omit the deadline and countdown metadata for an unexpiring link")
	}
}
