package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSelectedDataFolderLanguage(t *testing.T) {
	dir := t.TempDir()
	if tag, err := folderLanguage(dir); err != nil || tag != "" {
		t.Fatalf("new data folder should follow the system: %q, %v", tag, err)
	}
	path := filepath.Join(dir, "locale")
	for _, tag := range []string{"ja", "en", "zh-Hans"} {
		if err := os.WriteFile(path, []byte(tag+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := folderLanguage(dir); err != nil || got != tag {
			t.Errorf("restoring %s: %q, %v", tag, got, err)
		}
	}
	if err := os.WriteFile(path, []byte("invalid tag!"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := folderLanguage(dir); err == nil {
		t.Fatal("invalid locale must not reach SetLocale")
	}
}
