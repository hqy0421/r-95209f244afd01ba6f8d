package httpapi

import (
	"fmt"
	"net/http"

	"ribbonrelay/internal/catalog"
	"ribbonrelay/internal/material"
	"ribbonrelay/internal/proof"
)

func studioRoutes(mux *http.ServeMux, library *catalog.Store) {
	mux.HandleFunc("POST /v1/finish", jsonAction(http.StatusOK, proof.Finish))
	mux.HandleFunc("POST /v1/materials", jsonAction(http.StatusOK, material.Estimate))
	mux.HandleFunc("POST /v1/materials/sheet", func(w http.ResponseWriter, r *http.Request) {
		var body material.Input
		if !decode(w, r, &body) {
			return
		}
		result, err := material.Estimate(body)
		if err != nil {
			respond(w, http.StatusOK, nil, err)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="ribbonrelay-yarn.csv"`)
		_, _ = w.Write(material.Sheet(result))
	})
	mux.HandleFunc("GET /v1/catalog", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		for _, field := range []string{"q", "tag", "view"} {
			if len(query[field]) > 1 {
				respond(w, http.StatusOK, nil, fmt.Errorf("query parameter %s must appear at most once", field))
				return
			}
		}
		result, err := library.List(catalog.Query{Text: query.Get("q"), Tag: query.Get("tag"), View: query.Get("view")})
		respond(w, http.StatusOK, result, err)
	})
	mux.HandleFunc("POST /v1/catalog", jsonAction(http.StatusCreated, library.Add))
	mux.HandleFunc("GET /v1/catalog/{id}", func(w http.ResponseWriter, r *http.Request) {
		result, err := library.Read(r.PathValue("id"))
		respond(w, http.StatusOK, result, err)
	})
	mux.HandleFunc("POST /v1/catalog/{id}/revision", func(w http.ResponseWriter, r *http.Request) {
		jsonAction(http.StatusCreated, func(body catalog.Amend) (catalog.Card, error) {
			return library.Revise(r.PathValue("id"), body)
		})(w, r)
	})
	mux.HandleFunc("POST /v1/catalog/{id}/metadata", func(w http.ResponseWriter, r *http.Request) {
		jsonAction(http.StatusOK, func(body catalog.Edit) (catalog.Card, error) {
			return library.Edit(r.PathValue("id"), body)
		})(w, r)
	})
}
