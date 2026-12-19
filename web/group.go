package web

import (
	"net/http"

	"hakolink/internal/transferfmt"
)

// GroupFile describes a file that can be downloaded from a group link.
// Path must be the group member route for this file, not a local filesystem
// path or the file's direct link.
type GroupFile struct {
	Name string
	Size int64
	Path string
}

func (f GroupFile) DisplaySize() string {
	return transferfmt.Bytes(float64(f.Size))
}

type groupPageData struct {
	Brand pageBrand
	Name  string
	Files []GroupFile
}

// ServeGroupPage renders the current members of a group link.
func ServeGroupPage(w http.ResponseWriter, r *http.Request, name string, files []GroupFile) {
	serveHTMLPage(w, r, http.StatusOK, "group.html", groupPageData{
		Brand: brand,
		Name:  name,
		Files: files,
	})
}
