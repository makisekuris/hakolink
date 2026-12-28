package share

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSelectFolderFilePinsExplicitVersion(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "file.txt")
	writeFolderScanFile(t, path)
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	file, err := SelectFolderFile(path, info)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkFolderFile(file); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkFolderFile(file); err == nil {
		t.Fatal("changed explicit file was accepted")
	}
}

func TestSelectFolderFileUnderDirectoryAlias(t *testing.T) {
	// An explicit file can be under a system alias such as /tmp on macOS.
	root := t.TempDir()
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symbolic links unavailable: %v", err)
		}
		t.Fatal(err)
	}
	writeFolderScanFile(t, filepath.Join(root, "file.txt"))
	path := filepath.Join(alias, "file.txt")
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	file, err := SelectFolderFile(path, info)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkFolderFile(file); err != nil {
		t.Fatal(err)
	}
}
