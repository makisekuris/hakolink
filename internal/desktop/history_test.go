package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"

	"hakolink/internal/history"
)

func TestStartupUsesAdjacentDataDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	t.Chdir(t.TempDir())

	store, err := openDesktopData(dir, nil, func(error) (string, error) {
		t.Fatal("unexpected data folder picker")
		return "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	file := history.File{Path: filepath.Join(dir, "example.png"), Name: "example.png"}
	if err := store.RecordShare(file, history.Link{}); err != nil {
		t.Fatal(err)
	}

	reopened, err := history.Open(filepath.Join(dir, "history.json"))
	if err != nil {
		t.Fatal(err)
	}
	if files := reopened.Files(); len(files) != 1 || files[0].File.Path != file.Path {
		t.Fatalf("history in the app data directory contains %v, want %q", files, file.Path)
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
			if issue != nil {
				t.Fatalf("missing portable directory raised a warning: %v", issue)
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
