package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"ribbonrelay/internal/derive"
	"ribbonrelay/internal/draft"
	"ribbonrelay/internal/httpapi"
	"ribbonrelay/internal/layout"
	"ribbonrelay/internal/proof"
	"ribbonrelay/internal/weave"
	"ribbonrelay/internal/workroom"
)

func TestWorkshopHTTP(t *testing.T) {
	server := httptest.NewServer(httpapi.New(workroom.New()))
	t.Cleanup(server.Close)

	var band weave.Job
	readSample(t, "band.json", &band)

	var plan weave.Plan
	send(t, server, http.MethodPost, "/v1/compile", band, 200, &plan)
	if len(plan.Steps) != 4 {
		t.Fatalf("expected four picks, got %d", len(plan.Steps))
	}
	first := plan.Steps[0]
	if first.Pick != 0 || !reflect.DeepEqual(first.Raise, []int{0, 1}) ||
		first.From != weave.Right || first.To != weave.Left || first.Weft != "sand" {
		t.Fatalf("unexpected opening step: %+v", first)
	}

	var status workroom.Status
	send(t, server, http.MethodPost, "/v1/orders", band, 201, &status)
	if status.Cursor != 0 || status.Position.Side != weave.Right || len(status.Position.Raised) != 0 {
		t.Fatalf("wrong opening position: %+v", status)
	}
	path := "/v1/orders/" + status.ID
	var firstBatch, secondBatch workroom.Batch
	send(t, server, http.MethodPost, path+"/advance", map[string]int{"cursor": 0, "count": 2}, 200, &firstBatch)
	if firstBatch.Status.Cursor != 2 || firstBatch.Status.Position.Side != weave.Right ||
		!reflect.DeepEqual(firstBatch.Status.Position.Raised, []int{0, 1}) ||
		len(firstBatch.Status.OpenFloats) != 5 || len(firstBatch.Proof.Floats) != 0 {
		t.Fatalf("wrong partial replay: %+v", firstBatch)
	}
	wantOpen := proof.Float{End: -1, FirstPick: 0, LastPick: 1, Face: "back", Open: true}
	if firstBatch.Status.OpenFloats[0] != wantOpen {
		t.Fatalf("wrong first open float: %+v", firstBatch.Status.OpenFloats[0])
	}
	wantFace := []draft.Cell{
		{Color: "sand"}, {Raised: true, Color: "indigo"}, {Raised: true, Color: "linen"},
		{Color: "sand"}, {Color: "sand"},
	}
	if !reflect.DeepEqual(firstBatch.Proof.Rows[0].Cells, wantFace) {
		t.Fatalf("wrong opening face: %+v", firstBatch.Proof.Rows[0])
	}
	send(t, server, http.MethodPost, path+"/advance", map[string]int{"cursor": 0, "count": 1}, 409, nil)
	send(t, server, http.MethodPost, path+"/advance", map[string]int{"cursor": 2, "count": 3}, 422, nil)
	send(t, server, http.MethodGet, path, nil, 200, &status)
	if !reflect.DeepEqual(status, firstBatch.Status) {
		t.Fatalf("rejected submissions changed position: %+v", status)
	}

	send(t, server, http.MethodPost, path+"/advance", map[string]int{"cursor": 2, "count": 2}, 200, &secondBatch)
	wantClosed := wantOpen
	wantClosed.Open = false
	if !secondBatch.Status.Complete || len(secondBatch.Proof.Floats) != 5 ||
		secondBatch.Proof.Floats[0] != wantClosed || secondBatch.Steps[0].From != weave.Right {
		t.Fatalf("wrong final replay: %+v", secondBatch)
	}

	var transcript workroom.Transcript
	send(t, server, http.MethodGet, path+"/transcript?limit=4", nil, 200, &transcript)
	if !transcript.Status.Complete || !reflect.DeepEqual(transcript.Steps, plan.Steps) {
		t.Fatalf("wrong confirmed transcript: %+v", transcript)
	}

	var inspect proof.Report
	plan.Steps[0].Weft = "gold"
	body := map[string]any{"target": band, "observed": plan}
	send(t, server, http.MethodPost, "/v1/inspect", body, 200, &inspect)
	if len(inspect.Differences) != 3 || inspect.Differences[0] != (proof.Difference{
		Pick: 0, End: -1, Expected: draft.Cell{Color: "sand"}, Actual: draft.Cell{Color: "gold"},
	}) {
		t.Fatalf("wrong sample differences: %+v", inspect.Differences)
	}
	plan.Steps[1].From = weave.Right
	send(t, server, http.MethodPost, "/v1/inspect", body, 422, nil)
}

func TestDeriveHTTP(t *testing.T) {
	server := httptest.NewServer(httpapi.New(workroom.New()))
	t.Cleanup(server.Close)

	var request struct {
		Job   weave.Job       `json:"job"`
		From  *proof.Position `json:"from"`
		Picks []derive.Notes  `json:"picks"`
		Then  *derive.Moves   `json:"then"`
	}
	readSample(t, "derive.json", &request)

	var output struct {
		Steps    []weave.Step   `json:"steps"`
		Position proof.Position `json:"position"`
		Proof    proof.Report   `json:"proof"`
	}
	send(t, server, http.MethodPost, "/v1/derive", request, 200, &output)
	wantSteps := []weave.Step{
		{Pick: 3, Raise: []int{0, 1}, Lower: []int{2}, From: weave.Left, To: weave.Right, Weft: "moss"},
		{Pick: 4, Raise: []int{}, Lower: []int{1}, From: weave.Right, To: weave.Left, Weft: "sand"},
	}
	if !reflect.DeepEqual(output.Steps, wantSteps) {
		t.Fatalf("wrong derived steps: %+v", output.Steps)
	}
	wantPosition := proof.Position{NextPick: 5, Side: weave.Left, Raised: []int{-1, 0, 3}}
	if !reflect.DeepEqual(output.Position, wantPosition) {
		t.Fatalf("wrong position: %+v", output.Position)
	}
	if len(output.Proof.Differences) != 0 || len(output.Proof.Rows) != 6 {
		t.Fatalf("derived picks failed the proof: %+v", output.Proof)
	}
	wantFloat := proof.Float{End: -1, FirstPick: 2, LastPick: 4, Face: "front"}
	if len(output.Proof.Floats) != 2 || output.Proof.Floats[0] != wantFloat {
		t.Fatalf("wrong floats: %+v", output.Proof.Floats)
	}

	// A face color neither material can produce is a color conflict.
	request.Picks[0].Face[0] = "gold"
	var failure struct {
		Error     string            `json:"error"`
		Conflicts []derive.Conflict `json:"conflicts"`
	}
	send(t, server, http.MethodPost, "/v1/derive", request, 422, &failure)
	if len(failure.Conflicts) != 1 || failure.Conflicts[0] != (derive.Conflict{
		Pick: 3, End: 0, Kind: derive.Color,
		Detail: `face color "gold" matches neither warp "indigo" nor weft "moss"`,
	}) {
		t.Fatalf("wrong color conflict: %+v", failure)
	}

	// A noted mark that fights the only lift producing the color is a
	// structure conflict.
	readSample(t, "derive.json", &request)
	request.Picks[1].Marks = map[int]string{2: "U"}
	send(t, server, http.MethodPost, "/v1/derive", request, 422, &failure)
	if len(failure.Conflicts) != 1 || failure.Conflicts[0].Kind != derive.Structure ||
		failure.Conflicts[0].Pick != 4 || failure.Conflicts[0].End != 2 {
		t.Fatalf("wrong structure conflict: %+v", failure)
	}
}

func TestResizeHTTP(t *testing.T) {
	server := httptest.NewServer(httpapi.New(workroom.New()))
	t.Cleanup(server.Close)
	var request json.RawMessage
	readSample(t, "resize.json", &request)
	var output struct {
		Change layout.Change `json:"change"`
		Plan   weave.Plan    `json:"plan"`
		Proof  proof.Report  `json:"proof"`
	}
	send(t, server, http.MethodPost, "/v1/resize", request, 200, &output)
	change := output.Change
	if change.After.Left != 1 || change.After.Right() != 3 ||
		change.Retained != (layout.Interval{First: 1, Last: 3}) ||
		!reflect.DeepEqual(change.Removed, []layout.Interval{{First: -1, Last: 0}}) {
		t.Fatalf("wrong resized window: %+v", change)
	}
	if change.OldPeriod != (layout.Periods{
		Structure: 4, WarpColors: 3, Combined: 12, Visible: 5, TrailingEnds: 5, StartPhase: 11,
	}) || change.NewPeriod != (layout.Periods{
		Structure: 4, WarpColors: 3, Combined: 12, Visible: 3, TrailingEnds: 3, StartPhase: 1,
	}) {
		t.Fatalf("wrong periods: old %+v, new %+v", change.OldPeriod, change.NewPeriod)
	}
	if !reflect.DeepEqual(output.Plan.Steps[0].Raise, []int{1}) ||
		len(output.Proof.Differences) != 0 ||
		!reflect.DeepEqual(output.Proof.Rows[0].Cells, []draft.Cell{
			{Raised: true, Color: "linen"}, {Color: "sand"}, {Color: "sand"},
		}) {
		t.Fatalf("wrong recompiled strip: %+v", output)
	}
}

func readSample(t *testing.T, name string, dest any) {
	t.Helper()
	data, err := os.ReadFile("../../examples/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, dest); err != nil {
		t.Fatal(err)
	}
}

func send(t *testing.T, server *httptest.Server, method, path string, body any, code int, dest any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, server.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != code {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("%s %s: got %d, want %d, body %s", method, path, resp.StatusCode, code, data)
	}
	if dest != nil {
		if err := json.NewDecoder(resp.Body).Decode(dest); err != nil {
			t.Fatal(err)
		}
	}
}
