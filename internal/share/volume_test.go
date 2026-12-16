package share

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCleanVolumeRelativePath(t *testing.T) {
	for _, path := range []string{"", "/absolute", "../outside", "a/../../outside"} {
		if _, err := cleanVolumeRelativePath(path); err == nil {
			t.Errorf("cleanVolumeRelativePath(%q) accepted an unsafe path", path)
		}
	}
	for _, test := range []struct {
		input string
		want  string
	}{
		{".", "."},
		{"folder/file", "folder/file"},
		{"folder/./file", "folder/file"},
	} {
		got, err := cleanVolumeRelativePath(test.input)
		if err != nil || got != test.want {
			t.Errorf("cleanVolumeRelativePath(%q) = %q, %v; want %q", test.input, got, err, test.want)
		}
	}
}

func TestResolveVolumeRejectsUnknownVolume(t *testing.T) {
	_, err := resolveVolume("hakolink-test-volume-that-is-not-mounted", "file")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("resolveVolume returned %v, want os.ErrNotExist", err)
	}
}

func TestLocateAndResolveCurrentVolume(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "file")
	if err := os.WriteFile(path, []byte("volume test"), 0600); err != nil {
		t.Fatal(err)
	}
	volumeID, relativePath, err := locateVolume(path)
	if err != nil {
		t.Fatal(err)
	}
	if volumeID == "" {
		t.Skip("the current platform does not expose a stable volume identifier")
	}
	resolved, err := resolveVolume(volumeID, relativePath)
	if err != nil {
		t.Fatal(err)
	}
	resolvedID, resolvedRelativePath, err := locateVolume(resolved)
	if err != nil {
		t.Fatal(err)
	}
	if resolvedID != volumeID || resolvedRelativePath != relativePath {
		t.Fatalf("resolved volume = (%q, %q), want (%q, %q)", resolvedID, resolvedRelativePath, volumeID, relativePath)
	}
}
