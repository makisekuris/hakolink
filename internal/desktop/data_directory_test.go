package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPortableDataDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("hakolink_data", 0o700); err != nil {
		t.Fatal(err)
	}
	bundleBin := filepath.Join("My Copy.app", "Contents", "MacOS")
	bundleDataParent := bundleBin
	if runtime.GOOS == "darwin" {
		bundleDataParent = "."
	}
	plainMacOS := filepath.Join("tools", "Contents", "MacOS")
	for _, tc := range []struct{ name, binDir, dataParent string }{
		{"standalone", ".", "."},
		{"app bundle", bundleBin, bundleDataParent},
		{"ordinary MacOS directory", plainMacOS, plainMacOS},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			binDir := filepath.Join(root, tc.binDir)
			if err := os.MkdirAll(binDir, 0o700); err != nil {
				t.Fatal(err)
			}
			executable := filepath.Join(binDir, "hakolink-desktop")
			dir := filepath.Join(root, tc.dataParent, "hakolink_data")
			if got, err := portableDataDirectory(executable); got != dir || !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("missing directory: got (%q, %v), want (%q, os.ErrNotExist)", got, err, dir)
			}
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "history.json"), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			if got, err := portableDataDirectory(executable); got != dir || err != nil {
				t.Fatalf("existing directory: got (%q, %v), want (%q, nil)", got, err, dir)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 || entries[0].Name() != "history.json" {
				t.Fatalf("after write check: entries %v, error %v", entries, err)
			}
		})
	}
}

func TestPortableDataDirectoryInvalidEntry(t *testing.T) {
	for _, tc := range []struct {
		name   string
		create func(*testing.T, string) error
	}{
		{"regular file", func(_ *testing.T, path string) error { return os.WriteFile(path, nil, 0o600) }},
		{"dangling symlink", func(t *testing.T, path string) error {
			err := os.Symlink(path+"-missing", path)
			if err != nil && runtime.GOOS == "windows" {
				t.Skipf("cannot create a symlink: %v", err)
			}
			return err
		}},
		{"read-only directory", func(t *testing.T, path string) error {
			if runtime.GOOS == "windows" || os.Geteuid() == 0 {
				t.Skip("mode bits do not restrict directory writes in this environment")
			}
			return os.Mkdir(path, 0o500)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "hakolink_data")
			if err := tc.create(t, dir); err != nil {
				t.Fatal(err)
			}
			got, err := portableDataDirectory(filepath.Join(root, "hakolink-desktop"))
			if got != dir || err == nil || errors.Is(err, os.ErrNotExist) {
				t.Fatalf("existing invalid entry: got (%q, %v), want %q and a directory error", got, err, dir)
			}
		})
	}
}

func TestCheckDataDirectoryRequiresAbsolutePaths(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("hakolink_data", 0o700); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"", "hakolink_data"} {
		if err := checkDataDirectory(dir); err == nil {
			t.Errorf("accepted data directory %q", dir)
		}
	}
	if dir, err := portableDataDirectory("hakolink-desktop"); dir != "" || err == nil {
		t.Fatalf("relative executable gave (%q, %v)", dir, err)
	}
}
