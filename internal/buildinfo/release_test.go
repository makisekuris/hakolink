package buildinfo

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestCheckUpdateSelectsPublishedVersion(t *testing.T) {
	tests := []struct {
		name    string
		current string
		body    string
		want    string
	}{
		{"stable skips drafts and prereleases", "v1.9.0", `[
			{"tag_name":"v8.0.0","draft":true,"prerelease":false},
			{"tag_name":"v7.0.0","draft":false,"prerelease":true},
			{"tag_name":"v6.0.0-rc.1","draft":false,"prerelease":false},
			{"tag_name":"v1.10.0","draft":false,"prerelease":false,"html_url":"https://example.com/"},
			{"tag_name":"v1.9.1","draft":false,"prerelease":false},
			{"tag_name":"nightly","draft":false,"prerelease":false},
			{"tag_name":"v20","draft":false,"prerelease":false}
		]`, "v1.10.0"},
		{"prerelease numbers use numeric order", "v0.1.0-alpha.1", `[
			{"tag_name":"v0.1.0-alpha.10","draft":false,"prerelease":true},
			{"tag_name":"v0.1.0-alpha.2","draft":false,"prerelease":true}
		]`, "v0.1.0-alpha.10"},
		{"prerelease can upgrade to stable", "v1.0.0-rc.2", `[
			{"tag_name":"v1.0.0-rc.3","draft":false,"prerelease":true},
			{"tag_name":"v1.0.0","draft":false,"prerelease":false}
		]`, "v1.0.0"},
		{"same and older versions", "v1.0.0", `[
			{"tag_name":"v0.9.0","draft":false,"prerelease":false},
			{"tag_name":"v1.0.0","draft":false,"prerelease":false},
			{"tag_name":"v1.0.0+other","draft":false,"prerelease":false}
		]`, ""},
		{"empty release list", "v1.0.0", `[]`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := releaseClient(t, jsonPage(tt.body))
			got, err := checkUpdate(t.Context(), client, tt.current)
			if err != nil {
				t.Fatal(err)
			}
			var want Update
			if tt.want != "" {
				want = Update{Version: tt.want, URL: "https://github.com/makisekuris/hakolink/releases/tag/" + tt.want}
			}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestCheckUpdateChecksAllPages(t *testing.T) {
	first := jsonPage(`[{"tag_name":"v1.1.0","draft":false,"prerelease":false}]`)
	first.Header.Set("Link", `<https://api.github.com/repositories/1/releases?page=2>; rel="next"`)
	second := jsonPage(`[{"tag_name":"v2.0.0","draft":false,"prerelease":false}]`)
	second.Header.Set("Link", `<https://api.github.com/repositories/1/releases?page=1>; rel="prev"`)
	got, err := checkUpdate(t.Context(), releaseClient(t, first, second), "v1.0.0")
	if err != nil || got.Version != "v2.0.0" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestCheckUpdateRejectsIncompleteResults(t *testing.T) {
	for _, body := range []string{`[] trailing`, `null`, `{}`, `[{"tag_name":"v2.0.0"}]`} {
		got, err := checkUpdate(t.Context(), releaseClient(t, jsonPage(body)), "v1.0.0")
		if err == nil || got != (Update{}) {
			t.Errorf("body %q: got %+v, %v", body, got, err)
		}
	}

	first := jsonPage(`[{"tag_name":"v1.2.0","draft":false,"prerelease":false}]`)
	first.Header.Set("Link", `<https://api.github.com/repositories/1/releases?page=2>; rel="next"`)
	limited := jsonPage(`{"message":"rate limit exceeded"}`)
	limited.StatusCode = http.StatusForbidden
	got, err := checkUpdate(t.Context(), releaseClient(t, first, limited), "v1.0.0")
	if err == nil || !strings.Contains(err.Error(), "403") || got != (Update{}) {
		t.Errorf("rate-limited second page: got %+v, %v", got, err)
	}
}

func TestCheckUpdatePropagatesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if err := req.Context().Err(); err != nil {
			return nil, err
		}
		t.Fatal("request should be cancelled")
		return nil, nil
	})}
	if got, err := checkUpdate(ctx, client, "v1.0.0"); !errors.Is(err, context.Canceled) || got != (Update{}) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonPage(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func releaseClient(t *testing.T, pages ...*http.Response) *http.Client {
	t.Helper()
	served := 0
	t.Cleanup(func() {
		if served != len(pages) {
			t.Errorf("served %d of %d release pages", served, len(pages))
		}
	})
	return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if served >= len(pages) {
			t.Fatalf("unexpected request to %s", req.URL)
		}
		if req.Method != "GET" || req.URL.Scheme != "https" || req.URL.Host != "api.github.com" || req.URL.Path != "/repos/makisekuris/hakolink/releases" {
			t.Fatalf("unexpected release endpoint %s %s", req.Method, req.URL)
		}
		query := req.URL.Query()
		if query.Get("page") != strconv.Itoa(served+1) || query.Get("per_page") != "100" {
			t.Fatalf("unexpected page query %q", req.URL.RawQuery)
		}
		page := pages[served]
		served++
		return page, nil
	})}
}
