package sharing

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

type folderRow struct {
	item     share.FolderItem
	relative string
	picked   bool
}

type scanResult struct {
	share.FolderScan
	err error
}

type importResult struct {
	share.FolderResult
	err error
}

type folderImport struct {
	open                             bool
	root                             string
	remaining                        []string
	dropTarget                       history.Group // Original destination for the remaining paths.
	invalidate                       func()
	options                          share.FolderOptions
	target                           history.Group
	name, lifetimeHours, maxRequests string

	scan     <-chan scanResult
	commit   <-chan importResult
	cancel   context.CancelFunc
	stopping bool
	progress *atomic.Int64

	rows     []folderRow
	counts   folderCounts
	excluded map[string]bool
	issues   []share.FolderIssue
	issue    string
	details  bool
	list     ui.ListState
	receipt  *share.FolderResult
}

func (v View) startFolder(root string, target history.Group, remaining []string, invalidate func()) {
	name := strings.TrimSpace(filepath.Base(root))
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "导入文件"
	}
	names := make(map[string]bool, len(v.groups))
	for _, g := range v.groups {
		names[g.Name] = true
	}
	base := name
	for n := 2; names[name]; n++ {
		name = fmt.Sprintf("%s (%d)", base, n)
	}
	v.folder = &folderImport{
		open: true, root: root, remaining: remaining, invalidate: invalidate,
		name: name, target: target, dropTarget: target,
		excluded: make(map[string]bool),
		options:  share.FolderOptions{Recursive: true, ExcludeDir: v.History.DataDirectory()},
	}
	v.folder.rescan()
}

func (p *Panel) closeFolder() {
	if p.folder != nil && p.folder.cancel != nil {
		p.folder.cancel()
	}
	p.folder = nil
}

func (v View) nextFolder() {
	d := v.folder
	v.closeFolder()
	if len(d.remaining) > 0 {
		v.dropPaths(d.remaining, d.dropTarget, d.invalidate)
	}
}

// Workers own a single snapshot and a buffered result. An older scan cannot
// overwrite a new preview when the scope changes or the service restarts.
func (d *folderImport) rescan() {
	if d.cancel != nil {
		d.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan scanResult, 1)
	d.scan, d.cancel, d.issue = result, cancel, ""
	root, options, invalidate := d.root, d.options, d.invalidate
	go func() {
		scan, err := share.ScanFolder(ctx, root, options)
		result <- scanResult{scan, err}
		invalidate()
	}()
}

func (v View) finishFolderWork() {
	d := v.folder
	if d == nil {
		return
	}
	select {
	case scan := <-d.scan:
		d.cancel()
		d.scan, d.cancel = nil, nil
		if scan.err != nil {
			d.issue = scan.err.Error()
			d.rows, d.issues = nil, nil
			d.counts = folderCounts{}
			return
		}
		d.preview(scan.FolderScan, v.saved)
	case result := <-d.commit:
		d.cancel()
		d.commit, d.cancel, d.stopping = nil, nil, false
		if errors.Is(result.err, context.Canceled) {
			d.issue = "已取消导入，未保存任何更改。"
			return
		}
		if result.err != nil {
			d.issue = result.err.Error()
			return
		}
		if result.Group.ID != "" {
			delete(v.collapsed, result.Group.ID)
			v.revealGroup = result.Group.ID
		}
		if len(result.Issues)+len(d.issues) != 0 {
			d.receipt = &result.FolderResult
			d.issues = append(d.issues, result.Issues...)
			d.list = ui.ListState{}
			return
		}
		v.nextFolder()
	default:
	}
}

func (d *folderImport) preview(scan share.FolderScan, saved map[string]*history.Summary) {
	d.list = ui.ListState{}
	d.issues = scan.Issues
	d.rows = make([]folderRow, 0, len(scan.Files))
	for _, file := range scan.Files {
		old := saved[file.Path]
		if old != nil && !old.File.MatchesSizeAndTime(history.File{Size: file.Info.Size(), ModifiedAt: file.Info.ModTime()}) {
			d.issues = append(d.issues, share.FolderIssue{Path: file.Path, Err: errors.New("版本已变更，请单独添加共享并确认")})
			continue
		}
		d.rows = append(d.rows, folderRow{
			item:     share.FolderItem{FolderFile: file, Saved: old},
			relative: d.relative(file.Path),
			picked:   !d.excluded[file.Path] && (old == nil || old.Membership.GroupID == ""),
		})
	}
	d.recount()
}

func (d *folderImport) relative(path string) string {
	relative, err := filepath.Rel(d.root, path)
	if err != nil {
		return path
	}
	return relative
}

func (d *folderImport) changeTarget(target history.Group) {
	if target == d.target {
		return
	}
	d.target, d.issue = target, ""
	// Permission to move a member is specific to its destination.
	for i, row := range d.rows {
		if row.inGroup() {
			d.rows[i].picked = false
		}
	}
	d.recount()
}

func (d *folderImport) submit(server *share.Server, limits history.ShareLimits) {
	target := d.target
	if target.ID == "" {
		target.Name = strings.TrimSpace(d.name)
	}
	items := make([]share.FolderItem, 0, d.counts.chosen)
	for _, row := range d.rows {
		if row.picked {
			items = append(items, row.item)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan importResult, 1)
	progress := new(atomic.Int64)
	d.commit, d.cancel, d.progress, d.issue = done, cancel, progress, ""
	invalidate := d.invalidate
	go func() {
		last := time.Now()
		result, err := server.ImportFolder(ctx, target, items, limits, func(n int) {
			if time.Since(last) >= 100*time.Millisecond {
				progress.Store(int64(n))
				invalidate()
				last = time.Now()
			}
		})
		done <- importResult{result, err}
		invalidate()
	}()
}
