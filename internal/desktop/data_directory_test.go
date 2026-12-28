package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/adrg/xdg"

	"hakolink/internal/datadir"
)

func TestLinuxStartupUsesXDGDataHome(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux XDG defaults")
	}
	for _, tc := range []struct {
		name, dataHome string
	}{
		{"default", ""},
		{"relative path ignored", "relative"},
		{"custom directory", filepath.Join(t.TempDir(), "Custom Data")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Cleanup(xdg.Reload)
			t.Setenv("HOME", home)
			t.Setenv("XDG_DATA_HOME", tc.dataHome)
			xdg.Reload()
			want := filepath.Join(home, ".local", "share", "hakolink")
			if filepath.IsAbs(tc.dataHome) {
				want = filepath.Join(tc.dataHome, "hakolink")
			}
			testDataDirectoryRestart(t, want, defaultDataDirectory)
			entries, err := os.ReadDir(want)
			if err != nil || len(entries) != 1 || entries[0].Name() != "history.json" {
				t.Fatalf("after write check: entries %v, error %v", entries, err)
			}
		})
	}
}

func TestDataDirectoryRejectsInvalidHome(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("requires a per-user data directory")
	}
	root := t.TempDir()
	t.Chdir(root)
	t.Cleanup(xdg.Reload)
	t.Setenv("XDG_DATA_HOME", "")
	for _, home := range []string{"", "relative"} {
		t.Setenv("HOME", home)
		xdg.Reload()
		if dir, err := defaultDataDirectory(); err == nil {
			t.Fatalf("accepted HOME %q with data directory %q", home, dir)
		}
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("invalid home left files in the working directory: %v, %v", entries, err)
	}
}

func portableDataDirectory(executable string) (string, error) {
	dir, err := datadir.Portable(executable)
	if err != nil {
		return "", err
	}
	return ensureDataDirectory(dir, os.Mkdir)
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
			got, err := portableDataDirectory(filepath.Join(root, "hakolink-desktop.exe"))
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
	if dir, err := portableDataDirectory("hakolink-desktop.exe"); dir != "" || err == nil {
		t.Fatalf("relative executable gave (%q, %v)", dir, err)
	}
}
