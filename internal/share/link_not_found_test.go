package share

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"hakolink/web"
)

func linkRequest(s *Server, method, target string, accept ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, nil)
	r.Header["Accept"] = accept
	r.Header.Set("Content-Type", "application/octet-stream")
	w := httptest.NewRecorder()
	s.serveHTTP(w, r)
	return w
}

func checkLinkNotFound(t *testing.T, w *httptest.ResponseRecorder, method string, kind web.LinkKind, html bool) {
	t.Helper()
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
	contentType := "text/plain; charset=utf-8"
	if html {
		contentType = "text/html; charset=utf-8"
	}
	for name, want := range map[string]string{
		"Content-Type": contentType, "Cache-Control": "no-store",
		"Referrer-Policy": "no-referrer", "X-Content-Type-Options": "nosniff", "Vary": "Accept",
	} {
		if got := w.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if method == http.MethodHead {
		length, err := strconv.Atoi(w.Header().Get("Content-Length"))
		if w.Body.Len() != 0 || err != nil || length <= 0 {
			t.Fatalf("HEAD body length = %d, Content-Length = %q", w.Body.Len(), w.Header().Get("Content-Length"))
		}
		return
	}
	title, plain := "下载链接不可用", "404 page not found\n"
	if kind == web.ReceiveLink {
		title, plain = "上传链接不可用", "Not Found\n"
	}
	if html {
		if !strings.Contains(w.Body.String(), title) || w.Header().Get("Content-Length") != strconv.Itoa(w.Body.Len()) {
			t.Fatalf("HTML response lacks %q or its content length is incorrect", title)
		}
	} else if w.Body.String() != plain {
		t.Fatalf("plain body = %q, want %q", w.Body.String(), plain)
	}
}

func TestLinkNotFoundContentNegotiation(t *testing.T) {
	for _, scope := range []struct {
		path string
		kind web.LinkKind
	}{
		{"/r/private-key?name=private-name", web.ReceiveLink},
		{"/s/private-key?name=private-name", web.DownloadLink},
	} {
		t.Run(scope.path, func(t *testing.T) {
			for _, tc := range []struct {
				name   string
				accept []string
				html   bool
			}{
				{"absent", nil, false},
				{"wildcard", []string{"*/*"}, false},
				{"text wildcard", []string{"text/*"}, false},
				{"JSON", []string{"application/json"}, false},
				{"HTML", []string{"text/html"}, true},
				{"browser", []string{"text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"}, true},
				{"quality", []string{"application/json, text/html;q=0.2"}, true},
				{"case and parameters", []string{"TEXT/HTML; charset=utf-8; Q=1"}, true},
				{"multiple fields", []string{"application/json", "text/html"}, true},
				{"zero quality", []string{"text/html;q=0"}, false},
				{"zero with wildcard", []string{"text/html;q=0, */*;q=1"}, false},
				{"invalid quality", []string{"text/html;q=invalid"}, false},
				{"negative quality", []string{"text/html;q=-0.5"}, false},
				{"excess quality", []string{"text/html;q=2"}, false},
				{"NaN quality", []string{"text/html;q=NaN"}, false},
				{"malformed media type", []string{"text/html;broken"}, false},
				{"quoted HTML token", []string{`application/json; note="a,text/html,b", application/xml`}, false},
				{"quoted comma", []string{`text/html; note="a,b"`}, true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					s := handlerServer(t)
					for _, method := range []string{http.MethodGet, http.MethodHead} {
						w := linkRequest(s, method, scope.path, tc.accept...)
						checkLinkNotFound(t, w, method, scope.kind, tc.html)
						if strings.Contains(w.Body.String(), "private-key") || strings.Contains(w.Body.String(), "private-name") {
							t.Fatal("404 response reflected the requested key or query")
						}
					}
				})
			}
		})
	}
}

func TestLinkNotFoundRoutes(t *testing.T) {
	s := handlerServer(t)
	receive := openTestReceive(t, s, ReceiveOptions{Directory: t.TempDir(), Key: "Ab09", MaxBytes: 1024})
	s.CloseReceive(receive)
	path, file := addFile(t, s, "private-file.txt", []byte("original"))
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	// Browsing uses cached metadata. A file request discovers the deletion
	// and retires this key before the following not-found checks.
	download := linkRequest(s, http.MethodGet, file.LinkPath+"?download=1", "text/html")
	checkLinkNotFound(t, download, http.MethodGet, web.DownloadLink, true)
	for _, tc := range []struct {
		path string
		kind web.LinkKind
	}{
		{"/r/", web.ReceiveLink}, {receive, web.ReceiveLink}, {receive + "/extra", web.ReceiveLink},
		{"/s/", web.DownloadLink}, {file.LinkPath, web.DownloadLink},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			w := linkRequest(s, method, tc.path, "text/html")
			checkLinkNotFound(t, w, method, tc.kind, true)
			if strings.Contains(w.Body.String(), file.ID) || strings.Contains(w.Body.String(), file.Name) || strings.Contains(w.Body.String(), path) {
				t.Fatal("404 response exposed a file key, name, or local path")
			}
		}
	}
}

func TestLinkHTMLAcceptPreservesPlainMethodsAndRoutes(t *testing.T) {
	s := handlerServer(t)
	_, file := addFile(t, s, "download.txt", []byte("download"))
	receive := openTestReceive(t, s, ReceiveOptions{Directory: t.TempDir(), MaxBytes: 1024})
	for _, tc := range []struct {
		method, path, body, allow string
		status                    int
	}{
		{http.MethodGet, "/", "404 page not found\n", "", 404},
		{http.MethodGet, "/r", "404 page not found\n", "", 404},
		{http.MethodGet, "/s", "404 page not found\n", "", 404},
		{http.MethodGet, "/other", "404 page not found\n", "", 404},
		{http.MethodPost, "/r/unknown", "Not Found\n", "", 404},
		{http.MethodPut, "/r/unknown", "Not Found\n", "", 404},
		{http.MethodPost, "/s/unknown", "404 page not found\n", "", 404},
		{http.MethodPost, file.LinkPath, "Method Not Allowed\n", "GET, HEAD", 405},
		{http.MethodPut, receive, "Method Not Allowed\n", "GET, HEAD, POST", 405},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			w := linkRequest(s, tc.method, tc.path, "text/html")
			if w.Code != tc.status || w.Body.String() != tc.body || w.Header().Get("Allow") != tc.allow ||
				w.Header().Get("Content-Type") != "text/plain; charset=utf-8" || w.Header().Get("Vary") != "" {
				t.Fatalf("response = %d %q, headers %v", w.Code, w.Body, w.Header())
			}
		})
	}
}

func TestReceiveHTMLNotFoundPreservesGuessLimit(t *testing.T) {
	s := handlerServer(t)
	path := openTestReceive(t, s, ReceiveOptions{Directory: t.TempDir(), MaxBytes: 1024})
	for range maxReceiveMisses {
		checkLinkNotFound(t, linkRequest(s, http.MethodGet, "/r/unknown", "text/html"), http.MethodGet, web.ReceiveLink, true)
	}
	for _, target := range []string{"/r/unknown", path} {
		w := linkRequest(s, http.MethodGet, target, "text/html")
		if w.Code != http.StatusTooManyRequests || w.Body.String() != "Too Many Requests\n" ||
			w.Header().Get("Retry-After") != "60" || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
			t.Fatalf("throttled response = %d %q, headers %v", w.Code, w.Body, w.Header())
		}
	}
}
