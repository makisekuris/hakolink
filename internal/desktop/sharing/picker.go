package sharing

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/egoist/mygo"

	"hakolink/internal/desktop/locales"
	"hakolink/internal/history"
)

func (v View) chooseFiles() {
	v.choosePaths(false, history.Group{})
}

func (v View) chooseFolder(target history.Group) {
	v.choosePaths(true, target)
}

func (v View) choosePaths(folder bool, target history.Group) {
	server := v.Server()
	fromGroup := folder && v.groupEdit.open && v.groupEdit.op == addToGroup && !v.picking
	if server == nil || (v.busy() && !fromGroup) {
		return
	}
	v.picking = true
	kind := locales.ShareFileKind()
	if folder {
		kind = locales.ShareFolderKind()
	}
	window := v.Window
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: window, Title: locales.ShareSelectToShare(kind), ButtonLabel: locales.ShareSelect(), Multiple: !folder, Directory: folder,
		})
		window.Update(func() {
			if v.Server() != server {
				return // The picker belonged to a stopped service.
			}
			v.picking = false
			if err != nil {
				v.Report(locales.ShareUnableToSelect(kind), locales.Error(err))
				return
			}
			if folder && len(paths) != 0 {
				v.groupEdit = groupEdit{}
				v.startFolder(paths[0], target, nil, window.Invalidate)
			} else if !folder {
				v.sharePaths(paths)
			}
		})
	}()
}

// Each dropped directory gets one confirmation. Loose files keep the
// existing per-file dialog, including when mixed with directories.
func (v View) dropPaths(paths []string, invalidate func()) {
	for i, path := range paths {
		if info, err := os.Lstat(path); err == nil && info.IsDir() {
			rest := slices.Delete(slices.Clone(paths), i, i+1)
			rest = slices.DeleteFunc(rest, func(other string) bool { return filepath.Clean(path) == filepath.Clean(other) })
			v.startFolder(path, history.Group{}, rest, invalidate)
			return
		}
	}
	v.sharePaths(paths)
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
			v.Report(locales.ShareUnableToSelect(locales.ShareFileKind()), locales.Error(err))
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
