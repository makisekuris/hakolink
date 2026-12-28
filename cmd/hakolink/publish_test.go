package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/adrg/xdg"

	"hakolink/internal/datadir"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func publicationServer(t *testing.T) (*share.Server, *history.Store) {
	t.Helper()
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	server, err := share.Start(nil, 0, store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	return server, store
}

func publicationFile(t *testing.T, root, name string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(name), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func getPublication(t *testing.T, url string, status int) string {
	t.Helper()
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != status {
		t.Fatalf("GET %s returned %d, want %d", url, resp.StatusCode, status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestPublishPathsDirectFile(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	file := publicationFile(t, root, "report.txt")
	server, store := publicationServer(t)
	limits := history.ShareLimits{LifetimeHours: 1, MaxRequests: 2}
	path, err := publishPaths(t.Context(), server, []string{"report.txt"}, limits)
	if err != nil || !strings.HasPrefix(path, "/s/") {
		t.Fatalf("direct link = %q, %v", path, err)
	}
	if row, ok := store.Lookup(file); !ok || row.File.Limits != limits || row.Membership.GroupID != "" {
		t.Fatalf("direct share = %+v", row)
	}
	url := server.Links(path)[0].URL
	for range 2 {
		if body := getPublication(t, url, http.StatusOK); body != "report.txt" {
			t.Fatalf("direct download = %q", body)
		}
	}
	getPublication(t, url, http.StatusNotFound)
}

func TestPublishPathsFlatGroup(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	loose := publicationFile(t, root, "loose.txt")
	publicationFile(t, root, "unselected.txt")
	first := publicationFile(t, root, "A/nested/report.txt")
	second := publicationFile(t, root, "B/report.txt")
	publicationFile(t, root, "B/.hidden.txt")
	publicationFile(t, root, "A/.private/file.txt")
	server, store := publicationServer(t)
	limits := history.ShareLimits{LifetimeHours: 2, MaxRequests: 1}
	input := []string{"loose.txt", "A", first, "A/nested", "B", loose}
	path, err := publishPaths(t.Context(), server, input, limits)
	if err != nil || !strings.HasPrefix(path, "/g/") {
		t.Fatalf("group link = %q, %v", path, err)
	}
	catalog := store.Catalog()
	want := map[string]string{loose: "loose.txt", first: "A/nested/report.txt", second: "B/report.txt"}
	if len(catalog.Groups) != 1 || catalog.Groups[0].Name != "共享文件" || len(catalog.Files) != len(want) {
		t.Fatalf("catalog = %+v", catalog)
	}
	url := server.Links(path)[0].URL
	page := getPublication(t, url, http.StatusOK)
	if strings.Count(page, "report.txt") != 2 || !strings.Contains(page, "loose.txt") || strings.Contains(page, root) {
		t.Fatal("group page did not list the original files by name")
	}
	for _, row := range catalog.Files {
		body, ok := want[row.File.Path]
		if !ok || row.File.Limits != limits || row.Membership.GroupID != catalog.Groups[0].ID {
			t.Fatalf("unexpected member = %+v", row)
		}
		member := "/files/" + row.Membership.EntryKey
		if !strings.Contains(page, path+member) {
			t.Fatalf("missing download link for %q", row.File.Path)
		}
		if got := getPublication(t, url+member, http.StatusOK); got != body {
			t.Fatalf("member download = %q, want %q", got, body)
		}
		getPublication(t, url+member, http.StatusNotFound)
	}
	getPublication(t, url, http.StatusNotFound)
}

func TestPublishPathsGroupWithOneMember(t *testing.T) {
	root := t.TempDir()
	file := publicationFile(t, root, "Reports/nested/only.txt")
	for _, tc := range []struct {
		paths []string
		name  string
	}{
		{[]string{filepath.Join(root, "Reports")}, "Reports"},
		{[]string{file, file}, "共享文件"},
	} {
		server, store := publicationServer(t)
		path, err := publishPaths(t.Context(), server, tc.paths, history.ShareLimits{})
		if err != nil {
			t.Fatal(err)
		}
		catalog := store.Catalog()
		if len(catalog.Groups) != 1 || catalog.Groups[0].Name != tc.name || path != share.GroupLinkPath(catalog.Groups[0]) ||
			len(catalog.Files) != 1 || catalog.Files[0].File.Path != file {
			t.Fatalf("selection %q = %q, %+v", tc.paths, path, catalog)
		}
	}
}

func TestPublishPathsInvalidSelection(t *testing.T) {
	root := t.TempDir()
	file := publicationFile(t, root, "ok")
	empty := t.TempDir()
	publicationFile(t, empty, ".private")
	server, _ := publicationServer(t)
	for _, input := range [][]string{nil, {""}, {empty}, {os.DevNull}, {file, filepath.Join(root, "missing")}} {
		if path, err := publishPaths(t.Context(), server, input, history.ShareLimits{}); err == nil || path != "" {
			t.Fatalf("published %q as %q, %v", input, path, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := publishPaths(ctx, server, []string{file}, history.ShareLimits{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled selection = %v", err)
	}
	if len(server.Snapshot()) != 0 {
		t.Fatal("a rejected selection published a file")
	}
}

func TestPublishPathsSymlinks(t *testing.T) {
	root := t.TempDir()
	file := publicationFile(t, root, "ok")
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(file, alias); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symbolic links unavailable: %v", err)
		}
		t.Fatal(err)
	}
	server, _ := publicationServer(t)
	for _, input := range [][]string{{alias}, {file, alias}} {
		if path, err := publishPaths(t.Context(), server, input, history.ShareLimits{}); err == nil || path != "" || !strings.Contains(err.Error(), "alias") {
			t.Fatalf("explicit symlink %q = %q, %v", input, path, err)
		}
	}
	if _, err := publishPaths(t.Context(), server, []string{root}, history.ShareLimits{}); err != nil || len(server.Snapshot()) != 1 {
		t.Fatalf("folder including a symlink = %+v, %v", server.Snapshot(), err)
	}
}

func TestPublishPathsExcludesDesktopData(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("requires a per-user desktop data directory")
	}
	root := t.TempDir()
	t.Cleanup(xdg.Reload)
	t.Setenv("HOME", root)
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	xdg.Reload()
	dir, err := datadir.Default()
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(root, dir); err != nil || !filepath.IsLocal(rel) {
		t.Fatalf("desktop data path %q is outside temporary home %q", dir, root)
	}
	publicationFile(t, root, "visible.txt")
	publicationFile(t, dir, "private.txt")
	server, _ := publicationServer(t)
	path, err := publishPaths(t.Context(), server, []string{root}, history.ShareLimits{})
	if err == nil || !strings.Contains(err.Error(), dir) || path != "" || len(server.Snapshot()) != 0 {
		t.Fatalf("scan including desktop data = %q, %v", path, err)
	}
}

func TestPublishPathsReportsImportFailure(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("mode bits do not restrict file reads in this environment")
	}
	root := t.TempDir()
	publicationFile(t, root, "good.txt")
	bad := publicationFile(t, root, "bad.txt")
	if err := os.Chmod(bad, 0); err != nil {
		t.Fatal(err)
	}
	server, _ := publicationServer(t)
	path, err := publishPaths(t.Context(), server, []string{root}, history.ShareLimits{})
	if !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), bad) || path != "" {
		t.Fatalf("partially failed import = %q, %v", path, err)
	}
}
