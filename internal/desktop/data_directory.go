package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/adrg/xdg"
)

func defaultDataDirectory() (string, error) {
	switch runtime.GOOS {
	case "linux":
		// xdg uses / as the home directory when HOME is missing.
		if !filepath.IsAbs(os.Getenv("XDG_DATA_HOME")) && !filepath.IsAbs(os.Getenv("HOME")) {
			return "", errors.New("无法确定数据目录，请将 XDG_DATA_HOME 或 HOME 设为绝对路径")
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
		return "", fmt.Errorf("程序路径 %q 必须是绝对路径", executable)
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
		return fmt.Errorf("数据目录 %q 必须是绝对路径", dir)
	}
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if target, linkErr := os.Readlink(dir); linkErr == nil {
				return fmt.Errorf("数据目录 %q 指向的目标 %q 不存在", dir, target)
			}
		}
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%q 不是文件夹", dir)
	}
	probe, err := os.CreateTemp(dir, ".hakolink-*")
	if err != nil {
		return err
	}
	_, writeErr := probe.WriteString("x")
	return errors.Join(writeErr, probe.Close(), os.Remove(probe.Name()))
}
