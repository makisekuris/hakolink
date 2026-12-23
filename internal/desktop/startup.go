package desktop

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/desktop/settings"
	"hakolink/internal/history"
	"hakolink/internal/lan"
)

// Run opens the desktop window. Call it from the main goroutine.
func Run(addresses func() ([]lan.Address, error)) error {
	mygo.App.SetName(appName)
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	dataDir, issue := defaultDataDirectory()
	// MyGo sets up crash logging before the native folder picker is available.
	// Its path overrides use the directory as supplied, without creating it.
	mygo.App.SetPath(mygo.PathLogs, dataDir)
	mygo.App.SetPath(mygo.PathUserData, dataDir)

	a := &application{addresses: addresses, startupMark: &startupMark{}}
	mygo.App.OnSecondInstance(func([]string, string) {
		if a.window != nil {
			a.window.Restore()
			a.window.Focus()
		}
	})
	var startupErr, closeErr error
	var stopIconUpdates func()
	volumes, stopVolumes := context.WithCancel(context.Background())
	defer stopVolumes()
	mygo.App.WhenReady(func() {
		a.history, startupErr = openDesktopData(dataDir, issue, pickDataDirectory)
		if a.history == nil {
			mygo.App.Quit()
			return
		}
		if err := restoreFolderLanguage(dataDir, a.history.DataDirectory()); err != nil {
			a.report(locales.DataLanguageFailed(), err.Error())
		}
		a.initReceiveDirectory()
		a.initNotifications()
		a.settings.Appearance = settings.LoadAppearance()
		mygo.Theme.SetSource(a.settings.Appearance)
		a.window = mygo.NewWindow(mygo.WindowOptions{
			Title:           appName,
			TitleBarStyle:   mygo.TitleBarHidden,
			Width:           defaultWindowWidth,
			Height:          defaultWindowHeight,
			MinWidth:        minWindowWidth,
			MinHeight:       minWindowHeight,
			BackgroundColor: "light-dark(" + components.LightBackground + ", " + components.DarkBackground + ")",
			Content:         ui.View(a.view),
		})
		a.updateAppIcon()
		stopIconUpdates = mygo.Theme.OnUpdated(a.updateAppIcon)
		go a.watchVolumes(volumes)
		a.windowReady(a.window.Invalidate)
	})
	mygo.App.OnQuit(func() {
		stopVolumes()
		if stopIconUpdates != nil {
			stopIconUpdates()
		}
		closeErr = a.closeServer()
	})
	runErr := mygo.App.Run()
	return errors.Join(runErr, startupErr, closeErr)
}

// A nil store and nil error mean the owner cancelled the folder picker.
func openDesktopData(dir string, issue error, pick func(error) (string, error)) (*history.Store, error) {
	for {
		if dir != "" && issue == nil {
			store, err := history.Open(filepath.Join(dir, "history.json"))
			if err == nil {
				mygo.App.SetPath(mygo.PathUserData, dir)
				return store, nil
			}
			issue = err
		}
		selected, err := pick(issue)
		if err != nil || selected == "" {
			return nil, err
		}
		dir, issue = selected, checkDataDirectory(selected)
	}
}

func pickDataDirectory(issue error) (string, error) {
	if issue != nil {
		_, err := mygo.Dialog.Message(mygo.MessageOptions{
			Type: mygo.MessageWarning, Title: appName,
			Message: locales.DataChooseAgain(), Detail: locales.Error(issue),
		})
		if err != nil {
			return "", errors.Join(issue, err)
		}
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title: locales.DataChoose(), ButtonLabel: locales.DataUse(),
		Message:   locales.DataExplanation(),
		Directory: true, CreateDirectories: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}
