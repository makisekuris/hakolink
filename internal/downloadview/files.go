// Package downloadview combines saved download records and live transfers for the desktop and terminal.
package downloadview

import (
	"slices"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

// FilesByPath merges the saved history with live links. A path has at most one
// current link, but an older revoked link can still have readers draining.
func FilesByPath(catalog history.Catalog, live []share.Share) []share.Share {
	saved := catalog.Files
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
		if !link.Revoked || (!row.Enabled() && (row.Path == "" || link.File == row.File || link.SharedAt.After(row.SharedAt))) {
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
	byName := rows
	if catalog.ManualOrder {
		// The catalog already orders saved rows. Only live links
		// appended by the merge need a deterministic display order.
		byName = rows[len(saved):]
	}
	slices.SortFunc(byName, func(a, b share.Share) int {
		return a.File.CompareName(b.File)
	})
	return rows
}
