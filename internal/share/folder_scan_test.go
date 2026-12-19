package share

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestScanFolder(t *testing.T) {
	root := t.TempDir()
	writeFolderScanFile(t, filepath.Join(root, "top.txt"))
	writeFolderScanFile(t, filepath.Join(root, "nested", "child.txt"))
	writeFolderScanFile(t, filepath.Join(root, ".hidden.txt"))
	writeFolderScanFile(t, filepath.Join(root, ".hidden-dir", "hidden.txt"))
	exclude := filepath.Join(root, "data")
	writeFolderScanFile(t, filepath.Join(exclude, "private.txt"))

	scan, err := ScanFolder(t.Context(), root, FolderOptions{ExcludeDir: exclude})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := folderScanPaths(scan.Files), []string{filepath.Join(root, "top.txt")}; !slices.Equal(got, want) {
		t.Fatalf("non-recursive scan = %v, want %v; issues = %+v", got, want, scan.Issues)
	}

	scan, err = ScanFolder(t.Context(), root, FolderOptions{Recursive: true, ExcludeDir: exclude})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := folderScanPaths(scan.Files), []string{filepath.Join(root, "nested", "child.txt"), filepath.Join(root, "top.txt")}; !slices.Equal(got, want) {
		t.Fatalf("recursive scan = %v, want %v; issues = %+v", got, want, scan.Issues)
	}
	for _, file := range scan.Files {
		if !filepath.IsAbs(file.Path) || file.Info == nil || !file.Info.Mode().IsRegular() {
			t.Fatalf("invalid scan file = %+v", file)
		}
		if err := checkFolderFile(file); err != nil {
			t.Fatalf("fresh scan file %q failed check: %v", file.Path, err)
		}
	}

	if nested, err := ScanFolder(t.Context(), exclude, FolderOptions{Recursive: true, ExcludeDir: exclude}); err != nil {
		t.Fatal(err)
	} else if len(nested.Files) != 0 || len(nested.Issues) == 0 {
		t.Fatalf("direct selection below excluded directory = %+v", nested)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ScanFolder(ctx, root, FolderOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled scan error = %v", err)
	}
}

func TestCheckFolderFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "nested", "file.txt")
	writeFolderScanFile(t, path)
	scan, err := ScanFolder(t.Context(), root, FolderOptions{Recursive: true})
	if err != nil || len(scan.Files) != 1 {
		t.Fatalf("scan = %+v, %v", scan, err)
	}
	file := scan.Files[0]
	if err := checkFolderFile(file); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkFolderFile(file); err == nil {
		t.Fatal("metadata change was accepted")
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "replacement"), path); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symbolic links unavailable: %v", err)
		}
		t.Fatal(err)
	}
	if err := checkFolderFile(file); err == nil {
		t.Fatal("symbolic-link replacement was accepted")
	}
}

func writeFolderScanFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(path), 0600); err != nil {
		t.Fatal(err)
	}
}

func folderScanPaths(files []FolderFile) []string {
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	slices.Sort(paths)
	return paths
}

func TestScanFolderSkipsLinksAndPrivateDirectoryAliases(t *testing.T) {
	root := t.TempDir()
	private := filepath.Join(root, "data")
	sub := filepath.Join(private, "private", "child")
	writeFolderScanFile(t, filepath.Join(sub, "history.json"))
	writeFolderScanFile(t, filepath.Join(root, ".hidden", "file.txt"))
	writeFolderScanFile(t, filepath.Join(root, ".visible-on-request"))
	if err := os.Symlink(filepath.Dir(sub), filepath.Join(root, "alias")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symbolic links unavailable: %v", err)
		}
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(sub, "history.json"), filepath.Join(root, "direct")); err != nil {
		t.Fatal(err)
	}
	opts := FolderOptions{Recursive: true, IncludeHidden: true, ExcludeDir: private}
	scan, err := ScanFolder(t.Context(), root, opts)
	want := []string{filepath.Join(root, ".hidden", "file.txt"), filepath.Join(root, ".visible-on-request")}
	if err != nil || !slices.Equal(folderScanPaths(scan.Files), want) || len(scan.Issues) != 1 {
		t.Fatalf("hidden entries or data directory: %+v %v", scan, err)
	}
	for _, path := range []string{sub, filepath.Join(root, "alias", "child")} {
		nested, err := ScanFolder(t.Context(), path, opts)
		if err != nil || len(nested.Files) != 0 || len(nested.Issues) != 1 || !errors.Is(nested.Issues[0].Err, errFolderExcluded) {
			t.Fatalf("private data selection %q: %+v %v", path, nested, err)
		}
	}
	if _, err := ScanFolder(t.Context(), filepath.Join(root, "alias"), opts); err == nil {
		t.Fatal("root symlink accepted")
	}
}

func TestCheckFolderFileRejectsReplacedParentEvenWithSameFile(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	writeFolderScanFile(t, filepath.Join(sub, "visible.txt"))
	scan, err := ScanFolder(t.Context(), root, FolderOptions{Recursive: true})
	if err != nil || len(scan.Files) != 1 {
		t.Fatalf("scan: %+v %v", scan, err)
	}
	if err := os.Rename(sub, sub+"-moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sub+"-moved", sub); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symbolic links unavailable: %v", err)
		}
		t.Fatal(err)
	}
	if err := checkFolderFile(scan.Files[0]); err == nil {
		t.Fatal("a symlinked parent was accepted")
	}
}
