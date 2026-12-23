// Package datadir resolves desktop storage paths without creating or opening them.
package datadir

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/adrg/xdg"
)

func Default() (string, error) {
	switch runtime.GOOS {
	case "linux":
		// xdg uses / as the home directory when HOME is missing.
		if !filepath.IsAbs(os.Getenv("XDG_DATA_HOME")) && !filepath.IsAbs(os.Getenv("HOME")) {
			return "", errors.New("无法确定数据目录，请将 XDG_DATA_HOME 或 HOME 设为绝对路径")
		}
		return filepath.Join(xdg.DataHome, "hakolink"), nil
	case "darwin":
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(base) {
			return "", fmt.Errorf("数据目录 %q 必须是绝对路径", base)
		}
		return filepath.Join(base, "HakoLink"), nil
	}
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return Portable(executable)
}

func Portable(executable string) (string, error) {
	if !filepath.IsAbs(executable) {
		return "", fmt.Errorf("程序路径 %q 必须是绝对路径", executable)
	}
	return filepath.Join(filepath.Dir(executable), "hakolink_data"), nil
}
