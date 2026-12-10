package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// portableDataDirectory returns the sibling path even when the directory is
// missing or unusable. A missing directory reports os.ErrNotExist.
func portableDataDirectory(executable string) (string, error) {
	if !filepath.IsAbs(executable) {
		return "", fmt.Errorf("程序路径 %q 必须是绝对路径", executable)
	}
	parent := filepath.Dir(executable)
	if runtime.GOOS == "darwin" && filepath.Base(parent) == "MacOS" {
		contents := filepath.Dir(parent)
		bundle := filepath.Dir(contents)
		if filepath.Base(contents) == "Contents" && filepath.Ext(bundle) == ".app" {
			parent = filepath.Dir(bundle)
		}
	}
	dir := filepath.Join(parent, "hakolink_data")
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
