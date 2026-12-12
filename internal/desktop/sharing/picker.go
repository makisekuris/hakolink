package sharing

import (
	"path/filepath"

	"github.com/egoist/mygo"

	"hakolink/internal/history"
)

func (v View) chooseFiles() {
	p := v.Panel
	server := v.Server()
	if server == nil || p.busy() {
		return
	}
	p.picking = true
	window := v.Window
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: window, Title: "选择要共享的文件", ButtonLabel: "选择", Multiple: true,
		})
		window.Update(func() {
			if v.Server() != server {
				return // The picker belonged to a stopped service.
			}
			p.picking = false
			if err != nil {
				v.Report("无法选择文件", err.Error())
				return
			}
			v.sharePaths(paths)
		})
	}()
}

func (v View) sharePaths(paths []string) {
	p := v.Panel
	if v.Server() == nil || p.busy() || len(paths) == 0 {
		return
	}
	f := shareForm{open: true, saved: make(map[string]history.ShareLimits, len(paths))}
	for _, path := range paths {
		absolute, err := filepath.Abs(path)
		if err != nil {
			v.Report("无法选择文件", err.Error())
			return
		}
		if _, selected := f.saved[absolute]; !selected {
			f.files = append(f.files, absolute)
			f.saved[absolute] = history.ShareLimits{}
		}
	}
	for _, row := range v.History.Files() {
		if _, selected := f.saved[row.File.Path]; selected {
			f.saved[row.File.Path] = row.File.Limits
		}
	}
	p.form = f
	p.form.loadCurrent()
}
