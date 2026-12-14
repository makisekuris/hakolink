package share

import (
	"net/http/httptest"
	"testing"
)

func TestReceiveUploadOrigin(t *testing.T) {
	s := handlerServer(t)
	options := ReceiveOptions{Directory: t.TempDir(), MaxBytes: 16}
	link := openTestReceive(t, s, options)
	other := openTestReceive(t, s, options)
	token := s.inbox.byPath[link].uploadToken
	otherToken := s.inbox.byPath[other].uploadToken
	const public = "https://files.example:8443"
	const local = "127.0.0.1:7355"
	for _, tc := range []struct {
		name, host, origin, site, token string
		status                          int
	}{
		{"HTTPS tunnel rewrites Host", local, public, "same-origin", token, 204},
		{"tunnel preserves Host", "files.example:8443", public, "", token, 204},
		{"no session token", local, public, "same-origin", "", 403},
		{"other session", local, public, "same-origin", otherToken, 403},
		{"untrusted forwarding headers", local, public, "", token, 403},
		{"different port", "files.example", public, "", token, 403},
		{"cross-site", "files.example:8443", public, "cross-site", token, 403},
		{"same site but different origin", local, public, "same-site", token, 403},
		{"opaque origin", local, "null", "same-origin", token, 403},
		{"non-HTTP origin", local, "file://files.example", "same-origin", token, 403},
		{"path in origin", local, public + "/path", "same-origin", token, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", link+"?check=file&size=1", nil)
			r.Host = tc.host
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Content-Type", "application/octet-stream")
			r.Header.Set("X-Forwarded-Host", "files.example:8443")
			r.Header.Set("X-Forwarded-Proto", "https")
			if tc.site != "" {
				r.Header.Set("Sec-Fetch-Site", tc.site)
			}
			if tc.token != "" {
				r.Header.Set(uploadTokenHeader, tc.token)
			}
			w := httptest.NewRecorder()
			s.serveHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("check = %d, want %d", w.Code, tc.status)
			}
		})
	}
}
