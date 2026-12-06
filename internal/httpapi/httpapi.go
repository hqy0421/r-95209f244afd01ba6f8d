// Package httpapi exposes the weaving workbench as a JSON service.
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"ribbonrelay/internal/catalog"
	"ribbonrelay/internal/derive"
	"ribbonrelay/internal/layout"
	"ribbonrelay/internal/proof"
	"ribbonrelay/internal/weave"
	"ribbonrelay/internal/workroom"
)

const maxBodyBytes = 4 << 20

func New(room *workroom.Room) http.Handler {
	library, _ := catalog.Open("")
	return NewStudio(room, library)
}

func NewStudio(room *workroom.Room, library *catalog.Store) http.Handler {
	mux := http.NewServeMux()
	studioRoutes(mux, library)
	workbenchRoutes(mux)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /v1/compile", jsonAction(http.StatusOK, weave.Compile))
	mux.HandleFunc("POST /v1/inspect", jsonAction(http.StatusOK, inspect))
	mux.HandleFunc("POST /v1/derive", func(w http.ResponseWriter, r *http.Request) {
		var body deriveInput
		if !decode(w, r, &body) {
			return
		}
		output, err := derivePicks(body)
		var conflicts *derive.ConflictError
		if errors.As(err, &conflicts) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error": err.Error(), "conflicts": conflicts.Conflicts,
			})
			return
		}
		respond(w, http.StatusOK, output, err)
	})
	mux.HandleFunc("POST /v1/resize", jsonAction(http.StatusOK, resize))
	mux.HandleFunc("POST /v1/orders", jsonAction(http.StatusCreated, room.Open))
	mux.HandleFunc("GET /v1/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		result, err := room.Read(r.PathValue("id"))
		respond(w, http.StatusOK, result, err)
	})
	mux.HandleFunc("POST /v1/orders/{id}/advance", func(w http.ResponseWriter, r *http.Request) {
		handler := jsonAction(http.StatusOK, func(body advanceInput) (workroom.Batch, error) {
			if body.Cursor == nil {
				return workroom.Batch{}, fmt.Errorf("cursor is required")
			}
			return room.Advance(r.PathValue("id"), *body.Cursor, body.Count)
		})
		handler(w, r)
	})
	mux.HandleFunc("GET /v1/orders/{id}/transcript", func(w http.ResponseWriter, r *http.Request) {
		offset, err := queryInt(r, "offset", 0)
		if err != nil {
			respond(w, http.StatusOK, nil, err)
			return
		}
		limit, err := queryInt(r, "limit", workroom.MaxBatch)
		if err != nil {
			respond(w, http.StatusOK, nil, err)
			return
		}
		result, err := room.Transcript(r.PathValue("id"), offset, limit)
		respond(w, http.StatusOK, result, err)
	})
	return mux
}

type inspectInput struct {
	Target   weave.Job  `json:"target"`
	Observed weave.Plan `json:"observed"`
}

type deriveInput struct {
	Job   weave.Job       `json:"job"`
	From  *proof.Position `json:"from"`
	Picks []derive.Notes  `json:"picks"`
	Then  *derive.Moves   `json:"then"`
}

type deriveOutput struct {
	Steps    []weave.Step   `json:"steps"`
	Position proof.Position `json:"position"`
	Proof    proof.Report   `json:"proof"`
}

type resizeInput struct {
	Job    weave.Job `json:"job"`
	Width  int       `json:"width"`
	Anchor string    `json:"anchor"`
}

type resizeOutput struct {
	Change layout.Change `json:"change"`
	Plan   weave.Plan    `json:"plan"`
	Proof  proof.Report  `json:"proof"`
}

type advanceInput struct {
	Cursor *int `json:"cursor"`
	Count  int  `json:"count"`
}

func inspect(body inspectInput) (proof.Report, error) {
	return proof.Inspect(body.Target, body.Observed)
}

func derivePicks(body deriveInput) (deriveOutput, error) {
	result, err := derive.Solve(body.Job, derive.Request{
		From: body.From, Picks: body.Picks, Then: body.Then,
	})
	if err != nil {
		return deriveOutput{}, err
	}
	report, err := proof.Inspect(body.Job, result.Observed)
	if err != nil {
		return deriveOutput{}, fmt.Errorf("the derived picks cannot be followed by the draft: %w", err)
	}
	return deriveOutput{Steps: result.Steps, Position: result.Position, Proof: report}, nil
}

func resize(body resizeInput) (resizeOutput, error) {
	change, err := layout.WidthChange(body.Job.Chart, body.Job.Window, body.Width, body.Anchor)
	if err != nil {
		return resizeOutput{}, err
	}
	body.Job.Window = change.After
	plan, err := weave.Compile(body.Job)
	if err != nil {
		return resizeOutput{}, err
	}
	report, err := proof.Inspect(body.Job, plan)
	if err != nil {
		return resizeOutput{}, err
	}
	return resizeOutput{Change: change, Plan: plan, Proof: report}, nil
}

func jsonAction[Input, Output any](status int, action func(Input) (Output, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body Input
		if !decode(w, r, &body) {
			return
		}
		output, err := action(body)
		respond(w, status, output, err)
	}
}

func decode(w http.ResponseWriter, r *http.Request, destination any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		badJSON(w, err)
		return false
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		badJSON(w, err)
		return false
	}
	return true
}

func queryInt(r *http.Request, name string, fallback int) (int, error) {
	values, ok := r.URL.Query()[name]
	if !ok {
		return fallback, nil
	}
	if len(values) != 1 {
		return 0, fmt.Errorf("query field %s must appear once", name)
	}
	value, err := strconv.Atoi(values[0])
	if err != nil {
		return 0, fmt.Errorf("query field %s must be an integer", name)
	}
	return value, nil
}

func badJSON(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body is too large"})
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body must contain one JSON value matching the request fields"})
}

func respond(w http.ResponseWriter, status int, value any, err error) {
	if err == nil {
		writeJSON(w, status, value)
		return
	}
	switch {
	case errors.Is(err, workroom.ErrMissing), errors.Is(err, catalog.ErrMissing):
		status = http.StatusNotFound
	case errors.Is(err, workroom.ErrCursor), errors.Is(err, catalog.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, workroom.ErrCapacity), errors.Is(err, catalog.ErrFull):
		status = http.StatusServiceUnavailable
	case errors.Is(err, catalog.ErrIO):
		status = http.StatusInternalServerError
	default:
		status = http.StatusUnprocessableEntity
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
