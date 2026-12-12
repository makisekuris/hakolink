package sharing

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

// Files refreshes live and saved files each frame. Only visible lists poll archived files.
func (v View) Files(c *ui.Context, visible bool) []share.Share {
	p := v.Panel
	v.finishPublication()
	var saved []history.Summary
	if v.History != nil {
		saved = v.History.Files()
	}
	var live []share.Share
	if server := v.Server(); server != nil {
		live = server.Snapshot()
	}
	files := FilesByPath(saved, live)
	if p.sources != nil {
		p.sources.frame(c, files, visible)
	}
	return files
}

func hasShareLink(file share.Share) bool {
	return file.ID != "" && !file.Revoked
}

// Published reports whether a file currently accepts new downloads.
func Published(file share.Share) bool {
	return hasShareLink(file) && (file.Source.Kind == share.SourceOK || file.Source.Kind == share.SourceUnchecked)
}

// FilesByPath merges the saved history with live links. A path has at most one
// current link, but an older revoked link can still have readers draining.
func FilesByPath(saved []history.Summary, live []share.Share) []share.Share {
	rows := make([]share.Share, 0, len(saved)+len(live))
	byPath := make(map[string]int, len(saved)+len(live))
	for _, summary := range saved {
		byPath[summary.File.Path] = len(rows)
		rows = append(rows, share.Share{
			File: summary.File, HasRequests: summary.HasRequests, UsedRequests: summary.UsedRequests,
			Completed: summary.Completed, BytesSent: summary.BytesSent,
		})
	}
	for _, link := range live {
		i, exists := byPath[link.Path]
		if !exists {
			i = len(rows)
			byPath[link.Path] = i
			rows = append(rows, share.Share{})
		}
		row := &rows[i]
		if !link.Revoked || (!hasShareLink(*row) && (row.Path == "" || link.File == row.File || link.SharedAt.After(row.SharedAt))) {
			row.File, row.Source = link.File, link.Source
			row.UsedRequests = link.UsedRequests
			row.ID, row.LinkPath, row.Revoked = link.ID, link.LinkPath, link.Revoked
		}
		row.Active = append(row.Active, link.Active...)
		row.HasRequests = row.HasRequests || link.HasRequests
		// Saved totals already include every terminated request, including
		// requests completed under a currently published link.
		if i >= len(saved) {
			row.Completed += link.Completed
			row.BytesSent += link.BytesSent
		}
	}
	slices.SortFunc(rows, func(a, b share.Share) int {
		if cmp := strings.Compare(a.Name, b.Name); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.Path, b.Path)
	})
	return rows
}
