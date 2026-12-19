package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo"

	"hakolink/internal/history"
)

func TestMacOSStartupUsesApplicationSupport(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("requires the macOS user configuration directory")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "Library", "Application Support", "HakoLink")
	testDataDirectoryRestart(t, dir, defaultDataDirectory)
}

func TestWindowsStartupCreatesAndReusesAdjacentDataDirectory(t *testing.T) {
	root := t.TempDir()
	executable := filepath.Join(root, "hakolink-desktop.exe")
	testDataDirectoryRestart(t, filepath.Join(root, "hakolink_data"), func() (string, error) {
		return portableDataDirectory(executable)
	})
}

func testDataDirectoryRestart(t *testing.T, dir string, resolve func() (string, error)) {
	t.Helper()
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })

	start := func() *history.Store {
		t.Helper()
		t.Chdir(t.TempDir())
		path, issue := resolve()
		store, err := openDesktopData(path, issue, func(issue error) (string, error) {
			t.Fatalf("unexpected data folder picker: %v", issue)
			return "", nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if got, err := mygo.App.Path(mygo.PathUserData); err != nil || got != dir {
			t.Fatalf("preferences directory = %q, %v, want %q", got, err, dir)
		}
		return store
	}
	store := start()
	file := history.File{Path: filepath.Join(t.TempDir(), "example.png"), Name: "example.png"}
	if err := store.RecordShare(file, history.Link{}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, "history.json")); err != nil {
		t.Fatal(err)
	}
	mygo.App.SetPath(mygo.PathUserData, "")
	reopened := start()
	if files := reopened.Files(); len(files) != 1 || files[0].File.Path != file.Path {
		t.Fatalf("history in the app data directory contains %v, want %q", files, file.Path)
	}
}

func TestWindowsStartupPicksFolderWhenCreationFails(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("mode bits do not restrict directory writes in this environment")
	}
	root := t.TempDir()
	if err := os.Chmod(root, 0o500); err != nil {
		t.Fatal(err)
	}
	selected := t.TempDir()
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	dir, issue := portableDataDirectory(filepath.Join(root, "hakolink-desktop.exe"))
	store, err := openDesktopData(dir, issue, func(issue error) (string, error) {
		if !errors.Is(issue, os.ErrPermission) {
			t.Fatalf("expected a permission error, got %v", issue)
		}
		return selected, nil
	})
	if err != nil || store == nil {
		t.Fatalf("open selected directory: store %v, error %v", store, err)
	}
	if got, err := mygo.App.Path(mygo.PathUserData); err != nil || got != selected {
		t.Fatalf("preferences directory = %q, %v, want %q", got, err, selected)
	}
}

func TestStartupPicksWritableFolderForHistoryAndPreferences(t *testing.T) {
	base := t.TempDir()
	absent := filepath.Join(base, "hakolink_data")
	selected := t.TempDir()
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	record := history.File{Path: filepath.Join(base, "old.png"), Name: "old.png"}
	previous, err := history.Open(filepath.Join(selected, "history.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := previous.RecordShare(record, history.Link{}); err != nil {
		t.Fatal(err)
	}
	picks := 0
	store, err := openDesktopData(absent, os.ErrNotExist, func(issue error) (string, error) {
		picks++
		switch picks {
		case 1:
			if !errors.Is(issue, os.ErrNotExist) {
				t.Fatalf("expected the startup directory error, got %v", issue)
			}
			return filepath.Join(base, "no-longer-exists"), nil
		case 2:
			if issue == nil {
				t.Fatal("expected an error for the unusable selection")
			}
			return selected, nil
		default:
			t.Fatal("valid selection opened the picker again")
			return "", nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if rows := store.Files(); len(rows) != 1 || rows[0].File != record {
		t.Fatalf("expected the existing share in the chosen directory, got %v", rows)
	}
	if got, err := mygo.App.Path(mygo.PathUserData); err != nil || got != selected {
		t.Fatalf("preferences directory = %q, %v", got, err)
	}
	if _, err := os.Stat(absent); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("portable directory should still be absent, stat: %v", err)
	}
}

func TestStartupPicksAnotherFolderForInvalidHistory(t *testing.T) {
	dir, selected := t.TempDir(), t.TempDir()
	path := filepath.Join(dir, "history.json")
	const invalid = `{"files":{}}`
	if err := os.WriteFile(path, []byte(invalid), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	store, err := openDesktopData(dir, nil, func(issue error) (string, error) {
		if issue == nil {
			t.Fatal("expected a history error")
		}
		return selected, nil
	})
	if err != nil || store == nil {
		t.Fatalf("open selected directory: store %v, error %v", store, err)
	}
	if got, err := mygo.App.Path(mygo.PathUserData); err != nil || got != selected {
		t.Fatalf("data directory = %q, %v", got, err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != invalid {
		t.Fatalf("startup changed the rejected history: %s, %v", got, err)
	}
}

func TestCancelDataDirectoryPicker(t *testing.T) {
	store, err := openDesktopData(t.TempDir(), os.ErrPermission, func(issue error) (string, error) {
		if !errors.Is(issue, os.ErrPermission) {
			t.Fatalf("expected the reason the portable directory is unusable, got %v", issue)
		}
		return "", nil
	})
	if err != nil || store != nil {
		t.Fatalf("cancel returned store %v, error %v", store, err)
	}
}
