// Package sharing manages the shared file list, publication and download history.
package sharing

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/networkview"
	"hakolink/internal/share"
)

// Panel holds the sharing tab state across frames. Its zero value is ready for use.
type Panel struct {
	picking     bool
	publication <-chan error
	form        shareForm
	folder      *folderImport
	sources     *archiveSources
	list        ui.ListState
	drawer      drawerState
	removal     removeDialog
	collapsed   map[string]bool
	selected    selection
	groupEdit   groupEdit
	undoRequest *history.MoveUndo
	batch       groupBatch
	revealGroup string
}

// View binds the panel to the current frame. Async callbacks use Server
// to check whether their service session is still current.
type View struct {
	*Panel
	Server     func() *share.Server
	History    *history.Store
	Window     *mygo.Window
	Report     func(title, detail string)
	CopyText   func(*ui.Context, string, string)
	OpenFolder func(string) error
	ShowLinks  func(path, title string)
	Visibility networkview.Visibility

	// Files prepares this frame's saved rows for both the list and dialogs.
	groups      []history.Group
	saved       map[string]*history.Summary
	manualOrder bool
	drag        *dragFrame
}

func (p *Panel) busy() bool {
	return p.picking || p.form.open || p.folder != nil || p.publication != nil || p.groupEdit.open || p.batch.result != nil || p.batch.open
}

// Dialogs draws the sharing overlays after the main window content.
func (v View) Dialogs(c *ui.Context, files []share.Share) {
	if undo := v.undoRequest; undo != nil {
		v.undoRequest = nil
		v.undoDrop(undo)
		c.Invalidate()
	}
	v.fileDrawer(c, files)
	v.removeFileDialog(c)
	v.shareFormDialog(c, files)
	v.groupDialog(c, files)
	v.folderDialog(c, files)
	v.groupFailureDialog(c)
}

// ServerStopped invalidates work owned by the previous service session.
// Publication workers may still finish, but their buffered result is dropped
// and cannot mutate the next server's form or picker state.
func (p *Panel) ServerStopped() {
	p.closeFolder()
	p.publication = nil
	p.batch = groupBatch{}
	p.form = shareForm{}
	p.picking = false
	p.list = ui.ListState{}
}
