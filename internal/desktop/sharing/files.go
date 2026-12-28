package sharing

import (
	"hakolink/internal/downloadview"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

// Files binds the group catalog to this frame's View and returns the flat
// list for the tabs, file cards and drawer. Rendering never checks the filesystem.
// Source checks are started at launch or in response to a volume event.
func (v *View) Files() []share.Share {
	p := v.Panel
	v.finishPublication()
	p.finishGroupSharing()
	var catalog history.Catalog
	if v.History != nil {
		catalog = v.History.Catalog()
	}
	v.groups = catalog.Groups
	v.manualOrder = catalog.ManualOrder
	v.saved = make(map[string]*history.Summary, len(catalog.Files))
	for i := range catalog.Files {
		row := &catalog.Files[i]
		v.saved[row.File.Path] = row
	}
	v.finishFolderWork()
	var live []share.Share
	if server := v.Server(); server != nil {
		live = server.Snapshot()
	}
	files := downloadview.FilesByPath(catalog, live)
	if p.sources != nil {
		p.sources.merge(files)
	}
	return files
}

func hasShareLink(file share.Share) bool {
	return file.Enabled()
}
