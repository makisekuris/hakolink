package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/adrg/xdg"

	"hakolink/internal/desktop/locales"
)

func defaultDataDirectory() (string, error) {
	switch runtime.GOOS {
	case "linux":
		// xdg uses / as the home directory when HOME is missing.
		if !filepath.IsAbs(os.Getenv("XDG_DATA_HOME")) && !filepath.IsAbs(os.Getenv("HOME")) {
			return "", errors.New(locales.DataHomeMissing())
		}
		return ensureDataDirectory(filepath.Join(xdg.DataHome, "hakolink"), os.MkdirAll)
	case "darwin":
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return ensureDataDirectory(filepath.Join(base, appName), os.MkdirAll)
	}
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return portableDataDirectory(executable)
}

func portableDataDirectory(executable string) (string, error) {
	if !filepath.IsAbs(executable) {
		return "", errors.New(locales.DataExecutableAbsolute(executable))
	}
	return ensureDataDirectory(filepath.Join(filepath.Dir(executable), "hakolink_data"), os.Mkdir)
}

func ensureDataDirectory(dir string, mkdir func(string, os.FileMode) error) (string, error) {
	err := checkDataDirectory(dir)
	if !errors.Is(err, os.ErrNotExist) {
		return dir, err
	}
	if err := mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return dir, err
	}
	return dir, checkDataDirectory(dir)
}

func checkDataDirectory(dir string) error {
	if !filepath.IsAbs(dir) {
		return errors.New(locales.DataPathAbsolute(dir))
	}
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if target, linkErr := os.Readlink(dir); linkErr == nil {
				return errors.New(locales.DataLinkMissing(dir, target))
			}
		}
		return err
	}
	if !info.IsDir() {
		return errors.New(locales.DataNotFolder(dir))
	}
	probe, err := os.CreateTemp(dir, ".hakolink-*")
	if err != nil {
		return err
	}
	_, writeErr := probe.WriteString("x")
	return errors.Join(writeErr, probe.Close(), os.Remove(probe.Name()))
}
