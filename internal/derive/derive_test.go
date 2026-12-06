package derive_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"ribbonrelay/internal/derive"
	"ribbonrelay/internal/draft"
	"ribbonrelay/internal/proof"
	"ribbonrelay/internal/weave"
)

// The sample draft weaves ends -1..3 for picks 0..5. Warp color sand meets
// weft color sand on end 1 at even picks, so the face color alone cannot
// fix that cell's interlacement there.
func sampleJob() weave.Job {
	return weave.Job{
		Chart: draft.Chart{
			Warp: []string{"indigo", "sand", "rust"},
			Weft: []string{"sand", "moss"},
			Rows: []string{"UDDU", "DUUD", "DDUU", "UUDU"},
		},
		Window:     draft.Window{Left: -1, Width: 5, FirstPick: 0, Picks: 6},
		StartSide:  weave.Right,
		FloatLimit: 2,
	}
}

func sampleNotes() []derive.Notes {
	return []derive.Notes{
		{Pick: 3, Face: map[int]string{-1: "rust", 0: "indigo", 1: "sand", 2: "moss", 3: "indigo"}},
		{Pick: 4, Face: map[int]string{-1: "rust", 0: "indigo", 1: "sand", 2: "sand", 3: "indigo"}},
	}
}

func sampleFrom() *proof.Position {
	return &proof.Position{NextPick: 3, Side: weave.Left, Raised: []int{-1, 2, 3}}
}

func TestSolveReconnectsThroughSameColorCell(t *testing.T) {
	job := sampleJob()
	result, err := derive.Solve(job, derive.Request{From: sampleFrom(), Picks: sampleNotes()})
	if err != nil {
		t.Fatal(err)
	}
	// End 1 is up before pick 4 and its face stays sand either way, but the
	// following pick raises it, so it must be lowered already at pick 4.
	wantSteps := []weave.Step{
		{Pick: 3, Raise: []int{0, 1}, Lower: []int{2}, From: weave.Left, To: weave.Right, Weft: "moss"},
		{Pick: 4, Raise: []int{}, Lower: []int{1}, From: weave.Right, To: weave.Left, Weft: "sand"},
	}
	if !reflect.DeepEqual(result.Steps, wantSteps) {
		t.Fatalf("wrong derived steps: %+v", result.Steps)
	}
	wantPosition := proof.Position{NextPick: 5, Side: weave.Left, Raised: []int{-1, 0, 3}}
	if !reflect.DeepEqual(result.Position, wantPosition) {
		t.Fatalf("wrong resulting position: %+v", result.Position)
	}
	report, err := proof.Inspect(job, result.Observed)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Differences) != 0 {
		t.Fatalf("derived picks diverge from the draft: %+v", report.Differences)
	}
	wantFloats := []proof.Float{
		{End: -1, FirstPick: 2, LastPick: 4, Face: "front"},
		{End: 3, FirstPick: 2, LastPick: 4, Face: "front"},
	}
	if !reflect.DeepEqual(report.Floats, wantFloats) {
		t.Fatalf("wrong floats: %+v", report.Floats)
	}
}

func TestSolveAcceptsExplicitFollowingMoves(t *testing.T) {
	job := sampleJob()
	implicit, err := derive.Solve(job, derive.Request{From: sampleFrom(), Picks: sampleNotes()})
	if err != nil {
		t.Fatal(err)
	}
	explicit, err := derive.Solve(job, derive.Request{
		From:  sampleFrom(),
		Picks: sampleNotes(),
		Then:  &derive.Moves{Raise: []int{1, 2}, Lower: []int{-1, 0, 3}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(implicit.Steps, explicit.Steps) {
		t.Fatalf("explicit moves changed the derivation: %+v vs %+v", implicit.Steps, explicit.Steps)
	}
}

func TestColorsAloneCanLeaveTheLoomUnableToFollow(t *testing.T) {
	job := sampleJob()
	// Without the following pick's moves and without a noted mark, the
	// ambiguous end 1 keeps its previous lift at pick 4. The colors still
	// come out, but the draft's next pick can no longer be woven.
	movesOff := &derive.Moves{Raise: []int{2}, Lower: []int{-1, 0, 3}}
	result, err := derive.Solve(job, derive.Request{
		From: sampleFrom(), Picks: sampleNotes(), Then: movesOff,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.Steps[1].Lower, []int{}) {
		t.Fatalf("expected the free cell to keep its lift: %+v", result.Steps[1])
	}
	if _, err := proof.Inspect(job, result.Observed); err == nil ||
		!strings.Contains(err.Error(), "pick 5 moves end 1 to its current position") {
		t.Fatalf("expected the draft's next pick to break, got %v", err)
	}

	// A noted mark pins the cell instead and the proof replays cleanly.
	notes := sampleNotes()
	notes[1].Marks = map[int]string{1: "D"}
	fixed, err := derive.Solve(job, derive.Request{From: sampleFrom(), Picks: notes, Then: movesOff})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fixed.Steps[1].Lower, []int{1}) {
		t.Fatalf("noted mark was not honored: %+v", fixed.Steps[1])
	}
	report, err := proof.Inspect(job, fixed.Observed)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Differences) != 0 {
		t.Fatalf("marked derivation diverges: %+v", report.Differences)
	}
}

func TestColorConflict(t *testing.T) {
	notes := sampleNotes()
	notes[0].Face[0] = "gold"
	_, err := derive.Solve(sampleJob(), derive.Request{From: sampleFrom(), Picks: notes})
	var conflicts *derive.ConflictError
	if !errors.As(err, &conflicts) {
		t.Fatalf("expected a conflict error, got %v", err)
	}
	want := derive.Conflict{Pick: 3, End: 0, Kind: derive.Color,
		Detail: `face color "gold" matches neither warp "indigo" nor weft "moss"`}
	if len(conflicts.Conflicts) != 1 || conflicts.Conflicts[0] != want {
		t.Fatalf("wrong conflicts: %+v", conflicts.Conflicts)
	}
}

func TestStructureConflictFromMark(t *testing.T) {
	notes := sampleNotes()
	notes[1].Marks = map[int]string{2: "U"}
	_, err := derive.Solve(sampleJob(), derive.Request{From: sampleFrom(), Picks: notes})
	var conflicts *derive.ConflictError
	if !errors.As(err, &conflicts) || len(conflicts.Conflicts) != 1 {
		t.Fatalf("expected one conflict, got %v", err)
	}
	got := conflicts.Conflicts[0]
	if got.Kind != derive.Structure || got.Pick != 4 || got.End != 2 ||
		!strings.Contains(got.Detail, `noted U contradicts the lift required by face color "sand"`) {
		t.Fatalf("wrong conflict: %+v", got)
	}
}

func TestStructureConflictFromFollowingPick(t *testing.T) {
	_, err := derive.Solve(sampleJob(), derive.Request{
		From: sampleFrom(), Picks: sampleNotes(),
		Then: &derive.Moves{Raise: []int{0}},
	})
	var conflicts *derive.ConflictError
	if !errors.As(err, &conflicts) || len(conflicts.Conflicts) != 1 {
		t.Fatalf("expected one conflict, got %v", err)
	}
	got := conflicts.Conflicts[0]
	if got.Kind != derive.Structure || got.Pick != 4 || got.End != 0 ||
		!strings.Contains(got.Detail, "the following pick must find this end down, but the notes keep it up") {
		t.Fatalf("wrong conflict: %+v", got)
	}
}

func TestCurrentPositionMustMatchTheDraft(t *testing.T) {
	_, err := derive.Solve(sampleJob(), derive.Request{
		From:  &proof.Position{NextPick: 3, Side: weave.Left, Raised: []int{0, 2}},
		Picks: sampleNotes(),
	})
	if err == nil || !strings.Contains(err.Error(), "position before pick 3 does not match the draft") {
		t.Fatalf("expected a position mismatch, got %v", err)
	}
}

func TestSolveDefaultsToWindowStart(t *testing.T) {
	job := sampleJob()
	result, err := derive.Solve(job, derive.Request{Picks: []derive.Notes{
		{Pick: 0, Face: map[int]string{-1: "rust", 0: "indigo", 1: "sand", 2: "sand", 3: "indigo"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := weave.Step{Pick: 0, Raise: []int{-1, 0, 3}, Lower: []int{},
		From: weave.Right, To: weave.Left, Weft: "sand"}
	if !reflect.DeepEqual(result.Steps, []weave.Step{want}) {
		t.Fatalf("wrong opening step: %+v", result.Steps)
	}
	wantPosition := proof.Position{NextPick: 1, Side: weave.Left, Raised: []int{-1, 0, 3}}
	if !reflect.DeepEqual(result.Position, wantPosition) {
		t.Fatalf("wrong position: %+v", result.Position)
	}
}

func TestSolveRejectsBadRequests(t *testing.T) {
	job := sampleJob()
	cases := []struct {
		name string
		req  derive.Request
		want string
	}{
		{"no picks", derive.Request{}, "at least one pick"},
		{"gap between picks", derive.Request{Picks: []derive.Notes{{Pick: 1}}}, "consecutive from pick 0"},
		{"picks past window", derive.Request{From: sampleFrom(), Picks: make([]derive.Notes, 4)},
			"beyond last pick 5"},
		{"bad side", derive.Request{
			From:  &proof.Position{NextPick: 3, Side: "up", Raised: []int{-1, 2, 3}},
			Picks: sampleNotes()[:1],
		}, "current side must be left or right"},
		{"unsorted raised", derive.Request{
			From:  &proof.Position{NextPick: 3, Side: weave.Left, Raised: []int{3, -1}},
			Picks: sampleNotes()[:1],
		}, "increasing without repeats"},
		{"raised outside warp", derive.Request{
			From:  &proof.Position{NextPick: 3, Side: weave.Left, Raised: []int{9}},
			Picks: sampleNotes()[:1],
		}, "end 9 lies outside the warp"},
		{"face end outside warp", derive.Request{Picks: []derive.Notes{
			{Pick: 0, Face: map[int]string{4: "sand"}},
		}}, "outside the warp"},
		{"blank face color", derive.Request{Picks: []derive.Notes{
			{Pick: 0, Face: map[int]string{0: " "}},
		}}, "invalid face color"},
		{"bad mark", derive.Request{Picks: []derive.Notes{
			{Pick: 0, Marks: map[int]string{0: "X"}},
		}}, "not U or D"},
		{"moves overlap", derive.Request{
			From: sampleFrom(), Picks: sampleNotes(),
			Then: &derive.Moves{Raise: []int{1}, Lower: []int{1}},
		}, "cannot raise and lower end 1"},
		{"moves outside warp", derive.Request{
			From: sampleFrom(), Picks: sampleNotes(),
			Then: &derive.Moves{Raise: []int{8}},
		}, "end 8 lies outside the warp"},
		{"moves past window end", derive.Request{
			From:  &proof.Position{NextPick: 5, Side: weave.Left, Raised: []int{-1, 0, 3}},
			Picks: []derive.Notes{{Pick: 5, Face: map[int]string{1: "sand"}}},
			Then:  &derive.Moves{Raise: []int{1}},
		}, "no following pick exists"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := derive.Solve(job, tc.req)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
}
