package layout

import (
	"reflect"
	"testing"

	"ribbonrelay/internal/draft"
)

func TestCenteredWidenRetainsPhase(t *testing.T) {
	chart := draft.Chart{
		Warp: []string{"oat"}, Weft: []string{"ink"}, Rows: []string{"UDUD", "DUDU"},
	}
	window := draft.Window{Left: 0, Width: 3, FirstPick: -1, Picks: 3}
	got, err := WidthChange(chart, window, 6, "center")
	if err != nil {
		t.Fatal(err)
	}
	if got.After.Left != -1 || got.Retained != (Interval{0, 2}) ||
		!reflect.DeepEqual(got.Added, []Interval{{-1, -1}, {3, 4}}) {
		t.Fatalf("wrong centered extension: %+v", got)
	}
	if got.NewPeriod != (Periods{
		Structure: 2, WarpColors: 1, Combined: 2, Visible: 2, CompleteRepeats: 3, StartPhase: 1,
	}) {
		t.Fatalf("wrong repeated column signature: %+v", got.NewPeriod)
	}
}
