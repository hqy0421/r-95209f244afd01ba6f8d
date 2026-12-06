package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ribbonrelay/internal/catalog"
	"ribbonrelay/internal/httpapi"
	"ribbonrelay/internal/material"
	"ribbonrelay/internal/proof"
	"ribbonrelay/internal/weave"
	"ribbonrelay/internal/workroom"
)

func TestCatalogRetainsVersionsThroughRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "draft-cards.json")
	library, err := catalog.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(httpapi.NewStudio(workroom.New(), library))
	defer server.Close()
	var job weave.Job
	readSample(t, "band.json", &job)
	meta := catalog.Metadata{Name: "藏蓝工具带", Maker: "方工", Tags: []string{"Workshop", "WORKSHOP"}, Note: "旧织机"}
	var card catalog.Card
	send(t, server, "POST", "/v1/catalog", catalog.Create{Metadata: meta, Job: job}, 201, &card)
	first := card
	job.Window.Picks++
	send(t, server, "POST", "/v1/catalog/"+first.ID+"/revision",
		catalog.Amend{Version: 1, Job: job, Change: "加一道纬"}, 201, &card)
	send(t, server, "POST", "/v1/catalog/"+first.ID+"/metadata",
		catalog.Edit{Version: 1, Metadata: meta}, 409, nil)
	copy, err := catalog.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := copy.Read(first.ID)
	if err != nil || stored.Version != 2 || len(stored.Revisions) != 2 || stored.Revisions[0].Job.Window.Picks+1 != stored.Revisions[1].Job.Window.Picks {
		t.Fatalf("unexpected restart result %+v %v", stored, err)
	}
	results, err := copy.List(catalog.Query{Tag: "WORKSHOP", Text: "方工"})
	if err != nil || len(results) != 1 || !slices.Equal(results[0].Meta.Tags, []string{"workshop"}) {
		t.Fatalf("unexpected search %+v %v", results, err)
	}
	send(t, server, "POST", "/v1/catalog/"+first.ID+"/metadata",
		catalog.Edit{Version: 2, Metadata: meta, Archived: true}, 200, &card)
	send(t, server, "POST", "/v1/catalog/"+first.ID+"/revision",
		catalog.Amend{Version: 3, Job: job, Change: "改归档稿"}, 422, nil)
	var visible []catalog.Summary
	send(t, server, "GET", "/v1/catalog", nil, 200, &visible)
	if len(visible) != 0 {
		t.Fatal("archived card is listed as active")
	}
}

func TestFailedFileCommitLeavesOldCatalogReadable(t *testing.T) {
	base := filepath.Join(t.TempDir(), "library.json")
	shelf, err := catalog.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	var job weave.Job
	readSample(t, "band.json", &job)
	if err := os.Mkdir(base, 0o700); err != nil {
		t.Fatal(err)
	}
	_, err = shelf.Add(catalog.Create{Metadata: catalog.Metadata{Name: "试样", Maker: "工坊"}, Job: job})
	if err == nil {
		t.Fatal("expected failed replacement")
	}
	rows, err := shelf.List(catalog.Query{})
	if err != nil || len(rows) != 0 {
		t.Fatalf("failed write leaked draft: %+v %v", rows, err)
	}
}

func TestFinishUsesFaceAndStructureInAbsoluteRegion(t *testing.T) {
	server := httptest.NewServer(httpapi.New(workroom.New()))
	defer server.Close()
	var job weave.Job
	readSample(t, "band.json", &job)
	window := proof.Region{Left: -1, Right: 1, First: 0, Last: 1}
	var report proof.FinishReport
	send(t, server, "POST", "/v1/finish", proof.FinishRequest{Job: job, Range: &window}, 200, &report)
	if report.Total != 6 || report.Raised != 4 || report.Along[0].Coord != -1 || report.PeakAcross.Changes != 1 {
		t.Fatalf("unexpected region report %+v", report)
	}
	window.Left = -2
	send(t, server, "POST", "/v1/finish", proof.FinishRequest{Job: job, Range: &window}, 422, nil)
}

func TestMaterialsCountsActualWarpAndWeftWithSharedColors(t *testing.T) {
	var job weave.Job
	readSample(t, "band.json", &job)
	job.Chart.Weft[0] = "linen"
	model := material.Input{Job: job, Allowances: material.Allowances{EndsPerCM: 5, PicksPerCM: 4,
		WarpWasteMM: 90, WeftTailsMM: 5, LongShrink: 10, CrossShrink: 10, Run: 3},
		Prices: []material.Yarn{{Name: "linen", PricePerKG: 120, Tex: 50}}}
	server := httptest.NewServer(httpapi.New(workroom.New()))
	defer server.Close()
	var report material.Report
	send(t, server, "POST", "/v1/materials", model, 200, &report)
	if report.OnLoomWidthMM != 10 || report.FinishedLengthMM != 9 || len(report.MissingSpecifications) == 0 {
		t.Fatalf("unexpected dimensions or cost report %+v", report)
	}
	for _, found := range report.Materials {
		if found.Color == "linen" && (found.Ends != 1 || found.Picks != 2 || found.Grams == nil || found.Price == nil) {
			t.Fatalf("incorrect linen grouping: %+v", found)
		}
	}
	body, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.Post(server.URL+"/v1/materials/sheet", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/csv") {
		t.Fatalf("download failed: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
}

func TestStudioLoadsEmbeddedAssets(t *testing.T) {
	server := httptest.NewServer(httpapi.New(workroom.New()))
	defer server.Close()
	for _, path := range []string{"/", "/assets/studio.css", "/assets/main.mjs", "/assets/print-swatch.mjs"} {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("asset %s returned %d", path, response.StatusCode)
		}
	}
}
