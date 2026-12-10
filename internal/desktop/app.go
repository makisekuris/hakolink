// Package desktop runs the native window for the LAN file server.
package desktop

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"lanshare/internal/history"
	"lanshare/internal/lan"
	"lanshare/internal/share"
)

const (
	appName             = "HakoLink"
	defaultWindowWidth  = 720
	defaultWindowHeight = 520
)

// The UI thread owns these fields. Workers keep only the server and window
// from their own session and deliver results with Window.Update.
type application struct {
	addresses      func() ([]lan.Address, error)
	networkIssue   error
	startErr       error
	preferredPort  uint16
	settingsOpen   bool
	form           settingsForm
	release        releaseStatus
	appearance     mygo.ThemeSource
	appearanceErr  error
	appIconSource  mygo.ThemeSource
	window         *mygo.Window
	server         *share.Server
	history        *history.Store
	sources        *archiveSources
	serving        context.Context
	cancel         context.CancelFunc
	picking        bool
	tab            int
	list           ui.ListState
	drawer         drawerState
	links          linkDialog
	removal        removeDialog
	receiveRemoval receiveRemoveDialog
	receive        receiveControls
	toast          string
	problem        struct {
		open          bool
		title, detail string
	}
}

func (a *application) windowReady(invalidate func()) {
	if a.window != nil {
		a.sources = &archiveSources{update: a.window.Update, visible: true, next: time.Now().Add(archiveCheckInterval)}
		a.sources.merge(filesByPath(a.history.Files(), nil))
		a.sources.refresh()
		a.window.OnFocus(a.sources.refresh)
	}
	a.loadPreferences()
	a.start(invalidate)
	invalidate()
}

func (a *application) report(title, detail string) {
	a.problem.open = true
	a.problem.title = title
	a.problem.detail = detail
}

func (a *application) start(invalidate func()) {
	if a.server != nil {
		return
	}
	addresses, discoverErr := a.addresses()
	server, err := share.Start(addresses, a.preferredPort, a.history)
	if err != nil {
		a.startErr = errors.Join(err, discoverErr)
		return
	}
	a.startErr = nil
	a.server = server
	a.networkIssue = errors.Join(discoverErr, errors.Join(server.BindFailures()...))
	a.serving, a.cancel = context.WithCancel(context.Background())
	go watchTransfers(server, a.history, a.serving.Done(), invalidate)
	go watchSharedSources(server, a.serving.Done())
}

// Invalidate schedules a main-thread frame. The view reads a fresh snapshot
// there, so a queued redraw can never put a revoked link back on screen.
func watchTransfers(server *share.Server, store *history.Store, done <-chan struct{}, invalidate func()) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	var last []share.Share
	var lastRevision, lastReceiveRevision uint64
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			next := server.Snapshot()
			revision := store.Revision()
			receiveRevision := server.ReceiveRevision()
			if revision != lastRevision || receiveRevision != lastReceiveRevision || !reflect.DeepEqual(last, next) {
				last = next
				lastRevision = revision
				lastReceiveRevision = receiveRevision
				invalidate()
			}
		}
	}
}

func (a *application) closeServer() error {
	if a.server == nil {
		return nil
	}
	a.cancel()
	err := a.server.Close()
	a.receive.previous = a.receive.rows(a.server.ReceiveSnapshot())
	a.receive.currentNumbers = nil
	a.receive.form = receiveForm{}
	a.server, a.serving, a.cancel = nil, nil, nil
	a.networkIssue, a.links = nil, linkDialog{}
	a.picking, a.toast = false, ""
	a.list = ui.ListState{}
	return err
}

func (a *application) chooseFiles() {
	a.publishFiles(func(window *mygo.Window) ([]string, error) {
		return mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: window, Title: "选择要分享的文件", ButtonLabel: "分享", Multiple: true,
		})
	}, a.server.Share)
}

func (a *application) sharePaths(paths []string) {
	a.publishFiles(func(*mygo.Window) ([]string, error) { return paths, nil }, a.server.Share)
}

func (a *application) shareSaved(file history.File) {
	server := a.server
	a.publishFiles(func(*mygo.Window) ([]string, error) { return []string{file.Path}, nil }, func(string) (share.Share, error) {
		return server.ShareSaved(file)
	})
}

func (a *application) publishFiles(selectFiles func(*mygo.Window) ([]string, error), publish func(string) (share.Share, error)) {
	if a.server == nil || a.picking {
		return
	}
	a.picking = true
	server, window, done := a.server, a.window, a.serving.Done()
	go func() {
		paths, pickErr := selectFiles(window)
		var failures []string
		if pickErr == nil {
			for _, path := range paths {
				select {
				case <-done:
					return
				default:
				}
				if _, err := publish(path); err != nil {
					failures = append(failures, fmt.Sprintf("“%s”　%v", filepath.Base(path), err))
				}
			}
		}
		window.Update(func() {
			if a.server != server {
				return // The picker belonged to a session that was stopped.
			}
			a.picking = false
			switch {
			case pickErr != nil:
				a.report("无法选择文件", pickErr.Error())
			case len(failures) > 0:
				a.report(fmt.Sprintf("%d 个文件未能分享", len(failures)), strings.Join(failures, "\n"))
				if a.sources != nil {
					a.sources.refresh()
				}
			}
		})
	}()
}
