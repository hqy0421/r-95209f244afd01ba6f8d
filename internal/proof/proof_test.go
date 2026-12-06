package proof

import (
	"reflect"
	"testing"

	"ribbonrelay/internal/draft"
	"ribbonrelay/internal/weave"
)

func TestRejectedStepDoesNotAlterLoom(t *testing.T) {
	header := weave.Header{
		Window: draft.Window{Left: -2, Width: 2, FirstPick: -1, Picks: 2},
		Warp:   []string{"linen", "linen"}, StartSide: weave.Left,
	}
	loom, err := New(header, 1)
	if err != nil {
		t.Fatal(err)
	}
	step := weave.Step{Pick: -1, From: weave.Left, To: weave.Right, Weft: "linen", Raise: []int{-2}}
	bad := step
	bad.Lower = []int{-2}
	before := loom.Position()
	if _, _, err := loom.Apply(bad); err == nil || !reflect.DeepEqual(loom.Position(), before) {
		t.Fatalf("rejected step changed position: %+v", loom.Position())
	}
	row, _, err := loom.Apply(step)
	if err != nil {
		t.Fatal(err)
	}
	chart := draft.Chart{
		Warp: []string{"linen"}, Weft: []string{"linen"}, Rows: []string{"DU"},
	}
	differences := Compare(chart, -2, row)
	if len(differences) != 2 || differences[0].End != -2 ||
		!differences[0].Actual.Raised || differences[0].Expected.Raised {
		t.Fatalf("equal colors concealed a structural discrepancy: %+v", differences)
	}
}
