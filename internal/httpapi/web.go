package httpapi

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed web
var studioFiles embed.FS

func workbenchRoutes(mux *http.ServeMux) {
	view, err := fs.Sub(studioFiles, "web")
	if err != nil {
		panic(err)
	}
	handler := http.FileServer(http.FS(view))
	mux.Handle("GET /{$}", handler)
	mux.Handle("GET /assets/", handler)
}
