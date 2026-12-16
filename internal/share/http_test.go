package share

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoutesMatchPublishedPathsExactly(t *testing.T) {
	s := handlerServer(t)
	_, file := addFile(t, s, "download.txt", []byte("file"))
	receive := openTestReceive(t, s, ReceiveOptions{Directory: t.TempDir(), Key: "Ab09", MaxBytes: 10})
	for _, path := range []string{
		fmt.Sprintf("/s/%%%02X%s", file.ID[0], file.ID[1:]),
		"/s/./" + file.ID, "/%73/" + file.ID,
		"/r/%41b09", "/r/./Ab09", "/%72/Ab09",
	} {
		if out := linkRequest(s, http.MethodGet, path); out.Code != http.StatusNotFound {
			t.Errorf("GET %s returned %d, want 404", path, out.Code)
		}
	}
	for _, path := range []string{file.LinkPath, receive} {
		if out := linkRequest(s, http.MethodHead, path+"?q=ignored"); out.Code != http.StatusOK {
			t.Errorf("HEAD %s returned %d, want 200", path, out.Code)
		}
	}
}

func TestTransfersRecordSocketPeer(t *testing.T) {
	for _, tc := range []struct{ remote, ip string }{
		{"192.0.2.8:1234", "192.0.2.8"},
		{"[2001:db8::1]:1234", "2001:db8::1"},
		{"192.0.2.9", "192.0.2.9"},
	} {
		t.Run(tc.remote, func(t *testing.T) {
			s := handlerServer(t)
			_, file := addFile(t, s, "sent.txt", []byte("file"))
			path := openTestReceive(t, s, ReceiveOptions{Directory: t.TempDir(), MaxBytes: 10})
			get := httptest.NewRequest(http.MethodGet, file.LinkPath, nil)
			post := httptest.NewRequest(http.MethodPost, path+"?name=received.txt", strings.NewReader("data"))
			post.Header.Set("Content-Type", "application/octet-stream")
			for _, r := range []*http.Request{get, post} {
				r.RemoteAddr = tc.remote
				r.Header.Set("Forwarded", "for=203.0.113.2")
				r.Header.Set("X-Forwarded-For", "203.0.113.2")
				w := httptest.NewRecorder()
				s.serveHTTP(w, r)
				if w.Code >= 300 {
					t.Fatalf("%s returned %d", r.Method, w.Code)
				}
			}
			download := s.store.Downloads(file.Path)[0].Attempts[0]
			upload := s.ReceiveSnapshot()[0].Files[0]
			if download.IP != tc.ip || upload.IP != tc.ip {
				t.Errorf("download peer %q, upload peer %q, want %q", download.IP, upload.IP, tc.ip)
			}
		})
	}
}
