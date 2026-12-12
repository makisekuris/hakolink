// Package desktop runs the native window for the LAN file server.
package desktop

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/lan"
	"hakolink/internal/share"
)

const (
	appName             = "HakoLink"
	defaultWindowWidth  = 720
	defaultWindowHeight = 520
	minWindowWidth      = 600
	minWindowHeight     = 420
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
	startupMark    *startupMark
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
	shareForm      shareForm
	publication    <-chan error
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
		a.checkRelease()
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
	a.shareForm = shareForm{}
	a.publication = nil
	a.server, a.serving, a.cancel = nil, nil, nil
	a.networkIssue, a.links = nil, linkDialog{}
	a.picking, a.toast = false, ""
	a.list = ui.ListState{}
	return err
}
