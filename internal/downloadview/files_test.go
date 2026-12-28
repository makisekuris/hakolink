package downloadview

import (
	"slices"
	"testing"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

func TestFilesByPathKeepsManualCatalogOrderAndSortsNewLiveRows(t *testing.T) {
	catalog := history.Catalog{
		ManualOrder: true,
		Files: []history.Summary{
			{File: history.File{Path: "/zeta", Name: "zeta"}},
			{File: history.File{Path: "/alpha", Name: "alpha"}},
		},
	}
	live := []share.Share{
		{File: history.File{Path: "/charlie", Name: "charlie"}},
		{File: history.File{Path: "/bravo", Name: "bravo"}},
	}

	rows := FilesByPath(catalog, live)
	if got := filePaths(rows); !slices.Equal(got, []string{"/zeta", "/alpha", "/bravo", "/charlie"}) {
		t.Fatalf("manual catalog order with new live rows = %v", got)
	}
}

func TestFilesByPathSortsSavedAndLiveRowsByNameByDefault(t *testing.T) {
	catalog := history.Catalog{
		Files: []history.Summary{
			{File: history.File{Path: "/zeta", Name: "zeta"}},
			{File: history.File{Path: "/alpha", Name: "alpha"}},
		},
	}
	live := []share.Share{
		{File: history.File{Path: "/charlie", Name: "charlie"}},
		{File: history.File{Path: "/bravo", Name: "bravo"}},
	}

	rows := FilesByPath(catalog, live)
	if got := filePaths(rows); !slices.Equal(got, []string{"/alpha", "/bravo", "/charlie", "/zeta"}) {
		t.Fatalf("default name order = %v", got)
	}
}

func TestFilesByPathMergesLiveRowWithoutDuplicatingSavedTotals(t *testing.T) {
	const path = "/report.txt"
	catalog := history.Catalog{Files: []history.Summary{{
		File:         history.File{Path: path, Name: "report.txt"},
		HasRequests:  true,
		UsedRequests: 2,
		Completed:    3,
		BytesSent:    40,
	}}}
	live := []share.Share{{
		File:         history.File{Path: path, Name: "report.txt"},
		ID:           "current-link",
		LinkPath:     "/download/report.txt",
		UsedRequests: 4,
		Completed:    9,
		BytesSent:    100,
		Active:       []share.Transfer{{DownloadID: "active-download"}},
	}}

	rows := FilesByPath(catalog, live)
	if len(rows) != 1 {
		t.Fatalf("merged row count = %d, want 1", len(rows))
	}
	row := rows[0]
	if row.Path != path || row.ID != "current-link" || row.LinkPath != "/download/report.txt" {
		t.Fatalf("merged link identity = %+v", row)
	}
	if row.UsedRequests != 4 || row.Completed != 3 || row.BytesSent != 40 {
		t.Fatalf("merged counters = used %d completed %d bytes %d", row.UsedRequests, row.Completed, row.BytesSent)
	}
	if len(row.Active) != 1 || row.Active[0].DownloadID != "active-download" {
		t.Fatalf("merged active transfers = %+v", row.Active)
	}
}

func filePaths(rows []share.Share) []string {
	paths := make([]string, len(rows))
	for i, row := range rows {
		paths[i] = row.Path
	}
	return paths
}
