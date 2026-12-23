// Package desktop owns the native window, service lifetime and cross-panel dialogs.
// Each feature keeps a Panel across frames and receives current values and
// actions through its View. The components package holds shared layout rules.
package desktop

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/egoist/mygo"

	"hakolink/internal/desktop/locales"
	"hakolink/internal/desktop/receive"
	"hakolink/internal/desktop/settings"
	"hakolink/internal/desktop/sharing"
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
	addresses              func() ([]lan.Address, error)
	networkIssue, startErr error
	window                 *mygo.Window
	server                 *share.Server
	history                *history.Store
	serving                context.Context
	cancel                 context.CancelFunc

	tab           int
	sharing       sharing.Panel
	receive       receive.Panel
	settings      settings.Panel
	notifications notifications
	release       releaseStatus
	startupMark   *startupMark
	appIconSource mygo.ThemeSource
	links         linkDialog
	toast         string
	problem       struct {
		open          bool
		title, detail string
	}
}

func (a *application) windowReady(invalidate func()) {
	if a.window != nil {
		a.checkRelease()
	}
	a.settings.LoadPreferences()
	a.start(invalidate)
	if a.window != nil {
		var live []share.Share
		if a.server != nil {
			live = a.server.Snapshot()
		}
		a.sharing.WatchSources(a.window.Update, a.history.Files(), live)
	}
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
	server, err := share.Start(addresses, a.settings.Port, a.history)
	if err != nil {
		a.startErr = errors.Join(err, discoverErr)
		return
	}
	a.startErr = nil
	a.server = server
	a.networkIssue = errors.Join(discoverErr, errors.Join(server.BindFailures()...))
	a.serving, a.cancel = context.WithCancel(context.Background())
	go watchTransfers(server, a.history, a.serving.Done(), invalidate)
}

// Volume notifications belong to the window, including when the service
// is stopped. Resolve the current server only on the UI thread.
func (a *application) watchVolumes(ctx context.Context) {
	err := share.WatchVolumes(ctx, func(event share.VolumeEvent) {
		a.window.Update(func() {
			if ctx.Err() != nil {
				return
			}
			if a.server != nil {
				a.server.VolumeChanged(event)
			}
			a.sharing.VolumeChanged(event)
		})
	})
	if err != nil && ctx.Err() == nil {
		a.window.Update(func() {
			a.report(locales.VolumeWatchFailed(), locales.VolumeWatchDetail(err.Error()))
		})
	}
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
	a.receive.ServerStopped(a.server.ReceiveSnapshot())
	a.sharing.ServerStopped()
	a.server, a.serving, a.cancel = nil, nil, nil
	a.networkIssue, a.links, a.toast = nil, linkDialog{}, ""
	return err
}
