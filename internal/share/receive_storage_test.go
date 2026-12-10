package share

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/iotest"
)

func TestValidReceiveName(t *testing.T) {
	for _, name := range []string{"报告 2026.pdf", "résumé.tar.gz", "photo", strings.Repeat("a", 255)} {
		if !validReceiveName(name) {
			t.Errorf("rejected %q", name)
		}
	}
	for _, name := range []string{
		"", " ", ".", "..", ".upload-stage", ".DS_Store", " name", "name ", "name.",
		"../report", "/report", "a/b", "a\\b", "C:report", "a\x00b", "a\nb", "a\u0085b",
		"a\xff", strings.Repeat("界", 86),
	} {
		if validReceiveName(name) {
			t.Errorf("accepted %q", name)
		}
	}
}

func TestSaveReceivedPublishesAfterLastWrite(t *testing.T) {
	dir := t.TempDir()
	body := bytes.Repeat([]byte("payload"), 20000)
	var written int64
	saved, err := saveReceived(t.Context(), dir, "file.txt", bytes.NewReader(body), -1, int64(len(body)), func(delta int64) error {
		if delta <= 0 {
			t.Errorf("progress delta = %d", delta)
		}
		written += delta
		if _, err := os.Stat(filepath.Join(dir, "file.txt")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("final file visible during transfer: %v", err)
		}
		return nil
	})
	if err != nil || saved != "file.txt" || written != int64(len(body)) {
		t.Fatalf("saved %q, %d bytes, %v", saved, written, err)
	}
	got, err := os.ReadFile(filepath.Join(dir, saved))
	if err != nil || !bytes.Equal(body, got) {
		t.Fatalf("published file has %d bytes: %v", len(got), err)
	}
	empty, err := saveReceived(t.Context(), dir, "empty", strings.NewReader(""), 0, ReceiveDefaultMaxBytes, func(delta int64) error {
		return fmt.Errorf("empty file reported %d bytes", delta)
	})
	if err != nil || empty != "empty" {
		t.Fatalf("empty upload = %q, %v", empty, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("completed uploads left %v, %v", entries, err)
	}
}

func TestSaveReceivedConcurrentDuplicates(t *testing.T) {
	dir := t.TempDir()
	const original = "报告.tar.gz"
	if err := os.WriteFile(filepath.Join(dir, original), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	// A directory with the next name is occupied too.
	if err := os.Mkdir(filepath.Join(dir, "报告.tar (1).gz"), 0700); err != nil {
		t.Fatal(err)
	}
	const count = 12
	var saves [count]struct {
		body, name string
		err        error
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range saves {
		wg.Go(func() {
			<-start
			s := &saves[i]
			s.body = fmt.Sprintf("upload %d", i)
			s.name, s.err = saveReceived(t.Context(), dir, original, strings.NewReader(s.body), int64(len(s.body)), ReceiveDefaultMaxBytes, nil)
		})
	}
	close(start)
	wg.Wait()
	allNames := make(map[string]bool)
	for _, s := range saves {
		if s.err != nil {
			t.Fatal(s.err)
		}
		got, err := os.ReadFile(filepath.Join(dir, s.name))
		if err != nil || string(got) != s.body {
			t.Fatalf("%q contains %q, want %q, %v", s.name, got, s.body, err)
		}
		allNames[s.name] = true
	}
	for n := 2; n < count+2; n++ {
		if name := fmt.Sprintf("报告.tar (%d).gz", n); !allNames[name] {
			t.Errorf("missing copy %q", name)
		}
	}
	got, err := os.ReadFile(filepath.Join(dir, original))
	if err != nil || string(got) != "original" {
		t.Fatalf("original now contains %q, %v", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != count+2 {
		t.Fatalf("directory after concurrent saves: %v, %v", entries, err)
	}
}

func TestNumberedReceiveNameFitsFilesystem(t *testing.T) {
	ext := "." + strings.Repeat("e", 253)
	for _, tc := range []struct{ name, want string }{
		{"report", "report (1)"},
		{strings.Repeat("界", 83) + "ab.txt", strings.Repeat("界", 82) + " (1).txt"},
		{"x" + ext, "1" + ext},
	} {
		got, err := numberedReceiveName(tc.name, 1)
		if err != nil || got != tc.want || !validReceiveName(got) {
			t.Errorf("numbered name for %q = %q, %v", tc.name, got, err)
		}
	}
	if _, err := numberedReceiveName("x"+ext, 10); !errors.Is(err, errReceiveInput) {
		t.Errorf("overlong numbered basename: %v", err)
	}
}

func TestSaveReceivedLeavesExistingSymlink(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "report.txt")
	if err := os.Symlink("missing", link); err != nil {
		if errors.Is(err, os.ErrPermission) {
			t.Skipf("cannot create symlinks on this filesystem: %v", err)
		}
		t.Fatal(err)
	}
	got, err := saveReceived(t.Context(), dir, "report.txt", strings.NewReader("data"), 4, ReceiveDefaultMaxBytes, nil)
	if err != nil || got != "report (1).txt" {
		t.Fatalf("copy beside dangling symlink = %q, %v", got, err)
	}
	if target, err := os.Readlink(link); err != nil || target != "missing" {
		t.Fatalf("original symlink target = %q, %v", target, err)
	}
}

func TestPublishWithoutHardLink(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	const name = "报告.txt"
	if err := root.WriteFile(name, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, cause := range []error{errors.ErrUnsupported, syscall.EPERM} {
		if err := root.WriteFile(".stage", []byte(cause.Error()), 0600); err != nil {
			t.Fatal(err)
		}
		linkErr := &os.LinkError{Op: "link", Old: ".stage", New: name, Err: cause}
		saved, err := publishWithoutHardLink(t.Context(), root, ".stage", name, linkErr)
		folder, base, ok := strings.Cut(saved, "/")
		if err != nil || !ok || !strings.HasPrefix(folder, "upload-") || base != name {
			t.Fatalf("saved path = %q, %v", saved, err)
		}
		paths = append(paths, saved)
		got, err := root.ReadFile(filepath.FromSlash(saved))
		if err != nil || string(got) != cause.Error() {
			t.Fatalf("saved %q contains %q, %v", saved, got, err)
		}
		if _, err := root.Stat(".stage"); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("staged file remained after rename: %v", err)
		}
	}
	if paths[0] == paths[1] {
		t.Fatal("same-name fallback uploads shared a directory")
	}
	if got, err := root.ReadFile(name); err != nil || string(got) != "original" {
		t.Fatalf("original now contains %q, %v", got, err)
	}

	diskErr := &os.LinkError{Op: "link", Old: ".stage", New: name, Err: syscall.EACCES}
	if _, err := publishWithoutHardLink(t.Context(), root, ".stage", name, diskErr); err != diskErr {
		t.Errorf("ordinary permission error became %v", err)
	}
	if _, err := publishWithoutHardLink(t.Context(), root, ".missing", name, errors.ErrUnsupported); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("failed rename = %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 3 {
		t.Fatalf("failed fallback left an empty directory: %v, %v", entries, err)
	}
}

func TestSaveReceivedRejectsIncompleteUploadsAndCleansStaging(t *testing.T) {
	broken := errors.New("broken source")
	stop := errors.New("progress stopped")
	for _, tc := range []struct {
		label, name string
		src         io.Reader
		expected    int64
		progress    func(int64) error
		want        error
	}{
		{"unsafe name", "../escape", strings.NewReader(""), 0, nil, errReceiveInput},
		{"invalid length", "file", strings.NewReader(""), -2, nil, errReceiveInput},
		{"known oversized", "file", strings.NewReader(""), ReceiveDefaultMaxBytes + 1, nil, errReceiveTooLarge},
		{"shorter", "file", strings.NewReader("partial"), 10, nil, errReceiveInput},
		{"longer", "file", strings.NewReader("trailing"), 1, nil, errReceiveInput},
		{"read failure", "file", io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(broken)), -1, nil, errReceiveInput},
		{"progress failure", "file", strings.NewReader("partial"), -1, func(int64) error { return stop }, stop},
	} {
		t.Run(tc.label, func(t *testing.T) {
			dir := t.TempDir()
			name, err := saveReceived(t.Context(), dir, tc.name, tc.src, tc.expected, ReceiveDefaultMaxBytes, tc.progress)
			if name != "" || !errors.Is(err, tc.want) {
				t.Errorf("save = %q, %v, want %v", name, err, tc.want)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 0 {
				t.Fatalf("aborted upload left %v, %v", entries, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dir := t.TempDir()
	_, err := saveReceived(ctx, dir, "file", strings.NewReader("data"), 4, ReceiveDefaultMaxBytes, func(int64) error { cancel(); return nil })
	if !errors.Is(err, context.Canceled) {
		t.Errorf("canceled upload: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Errorf("canceled upload left %v, %v", entries, err)
	}
}

func TestCopyReceivedSizeLimitAndDiskFailure(t *testing.T) {
	const limit = 5
	for _, tc := range []struct {
		body     string
		maxBytes int64
		want     error
	}{
		{"12345", limit, nil}, {"123456", limit, errReceiveTooLarge},
		{"123456", math.MaxInt64, nil},
	} {
		var dst bytes.Buffer
		src := io.MultiReader(strings.NewReader(tc.body[:3]), strings.NewReader(tc.body[3:]))
		err := copyReceived(t.Context(), &dst, src, -1, tc.maxBytes, nil)
		if !errors.Is(err, tc.want) || int64(dst.Len()) > tc.maxBytes {
			t.Errorf("unknown-length body %q: wrote %d bytes, %v", tc.body, dst.Len(), err)
		}
	}
	file, err := os.CreateTemp(t.TempDir(), "closed")
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	err = copyReceived(t.Context(), file, strings.NewReader("data"), 4, limit, nil)
	if !errors.Is(err, os.ErrClosed) || errors.Is(err, errReceiveInput) {
		t.Errorf("disk failure attributed to source: %v", err)
	}
}
