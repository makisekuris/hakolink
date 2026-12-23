package desktop

import (
	"path/filepath"

	"github.com/egoist/mygo"

	"hakolink/internal/desktop/locales"
)

func (a *application) initReceiveDirectory() {
	a.settings.PickDirectory = a.pickReceiveDirectory
	dir, err := mygo.App.Path(mygo.PathDownloads)
	if err != nil {
		a.report(locales.DataDownloadsFailed(), err.Error())
	} else if filepath.IsAbs(dir) {
		a.settings.Downloads, a.settings.Directory = dir, dir
	}
}

// pickReceiveDirectory opens the system picker without blocking the window.
func (a *application) pickReceiveDirectory(initial string, done func(string, error)) {
	window := a.window
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: window, Title: locales.DataChooseReceive(), ButtonLabel: locales.CommonSelect(),
			DefaultPath: initial, Directory: true, CreateDirectories: true,
		})
		window.Update(func() {
			var path string
			if len(paths) > 0 {
				path = paths[0]
			}
			done(path, err)
		})
	}()
}
