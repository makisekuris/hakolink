package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"hakolink/internal/datadir"
)

func defaultDataDirectory() (string, error) {
	dir, err := datadir.Default()
	if err != nil {
		return "", err
	}
	mkdir := os.Mkdir
	if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		mkdir = os.MkdirAll
	}
	return ensureDataDirectory(dir, mkdir)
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
