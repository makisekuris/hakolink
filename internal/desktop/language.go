package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"

	"hakolink/internal/desktop/locales"
)

// MyGo reads the language before WhenReady. On Windows and Linux the owner
// can then choose a different PathUserData, whose language must apply before
// the window opens. macOS keeps its choice in the application defaults.
func restoreFolderLanguage(initialDir, dir string) error {
	if dir == initialDir || runtime.GOOS == "darwin" || strings.TrimSpace(os.Getenv("MYGO_LOCALE")) != "" {
		return nil
	}
	tag, err := folderLanguage(dir)
	if err != nil {
		return err
	}
	if tag != mygo.App.ChosenLocale() {
		mygo.App.SetLocale(tag)
	}
	return nil
}

func folderLanguage(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "locale"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	tag := strings.TrimSpace(string(data))
	normalized := i18n.Normalize(tag)
	if tag != "" && normalized == "" {
		return "", errors.New(locales.DataInvalidLanguage())
	}
	return normalized, nil
}
