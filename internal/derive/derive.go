// Package derive reconstructs pick steps from partial workshop notes.
//
// The workshop often knows only the face colors of the next few picks, a few
// noted interlacement marks, and the predetermined lift change of the pick
// that follows. Derivation works from the material color cycles, the current
// loom position and those notes alone; it never reads the draft's
// interlacement rows for the picks being derived. Cells whose warp and weft
// share a color stay ambiguous unless a noted mark or the following pick's
// moves pin them down. Free cells keep their previous lift, so the shed
// stays still whenever the notes allow it.
package derive

import (
	"fmt"
	"slices"
	"strings"

	"ribbonrelay/internal/draft"
	"ribbonrelay/internal/proof"
	"ribbonrelay/internal/weave"
)

// Conflict kinds reported back to the workshop.
const (
	// Color marks a cell whose required face color cannot come from the
	// warp or the weft at all.
	Color = "color"
	// Structure marks a cell where the colors are producible but the noted
	// interlacement or the following pick's moves cannot be satisfied.
	Structure = "structure"
)

// Conflict reports one cell that the notes cannot satisfy.
type Conflict struct {
	Pick   int    `json:"pick"`
	End    int    `json:"end"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

// ConflictError lists every cell that blocked a derivation.
type ConflictError struct {
	Conflicts []Conflict
}

func (e *ConflictError) Error() string {
	parts := make([]string, len(e.Conflicts))
	for i, c := range e.Conflicts {
		parts[i] = fmt.Sprintf("pick %d end %d: %s (%s conflict)", c.Pick, c.End, c.Detail, c.Kind)
	}
	return "notes cannot be woven: " + strings.Join(parts, "; ")
}

// Moves is the predetermined lift change of the pick that follows the
// derived ones: every end in Raise must be found down, every end in Lower
// must be found up.
type Moves struct {
	Raise []int `json:"raise"`
	Lower []int `json:"lower"`
}

// Notes gives the known facts about one pick to derive: Face holds the
// required front colors by absolute end, Marks holds noted interlacement
// ("U" or "D") by absolute end. Both may be sparse or empty.
type Notes struct {
	Pick  int            `json:"pick"`
	Face  map[int]string `json:"face"`
	Marks map[int]string `json:"marks"`
}

// Request is a derivation problem: start at From, weave Picks, and leave
// the loom ready for Then. A nil From starts at the window's first pick on
// the job's start side with every end down. A nil Then takes the following
// step from the compiled draft when one remains in the window.
type Request struct {
	From  *proof.Position `json:"from"`
	Picks []Notes         `json:"picks"`
	Then  *Moves          `json:"then"`
}

// Result carries the derived steps, the position they reach, and a
// full-window plan that splices them into the compiled draft so the
// existing proof can replay them against the finished draft.
type Result struct {
	Steps    []weave.Step
	Position proof.Position
	Observed weave.Plan
}

// Solve derives pick steps for the requested notes.
func Solve(job weave.Job, req Request) (Result, error) {
	if err := job.Validate(); err != nil {
		return Result{}, err
	}
	plan, err := weave.Compile(job)
	if err != nil {
		return Result{}, err
	}
	w := job.Window
	from, err := startPosition(job, plan, req.From)
	if err != nil {
		return Result{}, err
	}
	if len(req.Picks) < 1 {
		return Result{}, fmt.Errorf("at least one pick must be derived")
	}
	last := w.FirstPick + w.Picks - 1
	if from.NextPick+len(req.Picks)-1 > last {
		return Result{}, fmt.Errorf("picks run past the window: pick %d is beyond last pick %d",
			from.NextPick+len(req.Picks)-1, last)
	}
	for i, notes := range req.Picks {
		if err := checkNotes(job, notes, from.NextPick+i); err != nil {
			return Result{}, err
		}
	}
	then, err := connection(plan, w, from.NextPick+len(req.Picks), req.Then)
	if err != nil {
		return Result{}, err
	}

	chosen, err := weaveRows(job, req.Picks, from, then)
	if err != nil {
		return Result{}, err
	}

	steps := make([]weave.Step, 0, len(req.Picks))
	side := from.Side
	state := make([]bool, w.Width)
	for _, end := range from.Raised {
		state[end-w.Left] = true
	}
	for i, notes := range req.Picks {
		step := weave.Step{
			Pick: notes.Pick, From: side, To: side.Opposite(),
			Weft: job.Chart.WeftAt(notes.Pick), Raise: []int{}, Lower: []int{},
		}
		for j := 0; j < w.Width; j++ {
			end := w.Left + j
			switch {
			case chosen[i][j] && !state[j]:
				step.Raise = append(step.Raise, end)
			case !chosen[i][j] && state[j]:
				step.Lower = append(step.Lower, end)
			}
		}
		state = chosen[i]
		steps = append(steps, step)
		side = step.To
	}

	position := proof.Position{NextPick: from.NextPick + len(req.Picks), Side: side, Raised: []int{}}
	for j, up := range state {
		if up {
			position.Raised = append(position.Raised, w.Left+j)
		}
	}
	cut := from.NextPick - w.FirstPick
	observed := weave.Plan{
		Header: plan.Header,
		Steps:  slices.Concat(plan.Steps[:cut], steps, plan.Steps[cut+len(req.Picks):]),
	}
	return Result{Steps: steps, Position: position, Observed: observed}, nil
}

// startPosition validates the requested starting position and replays the
// compiled draft up to it, refusing positions the draft never passes through.
func startPosition(job weave.Job, plan weave.Plan, given *proof.Position) (proof.Position, error) {
	w := job.Window
	from := proof.Position{NextPick: w.FirstPick, Side: job.StartSide, Raised: []int{}}
	if given != nil {
		from = *given
	}
	if !from.Side.Valid() {
		return from, fmt.Errorf("current side must be left or right")
	}
	if from.NextPick < w.FirstPick || from.NextPick > w.FirstPick+w.Picks-1 {
		return from, fmt.Errorf("current pick %d lies outside the window", from.NextPick)
	}
	if err := checkEnds(from.Raised, w); err != nil {
		return from, fmt.Errorf("current raised ends: %w", err)
	}
	loom, err := proof.New(plan.Header, job.FloatLimit)
	if err != nil {
		return from, err
	}
	for _, step := range plan.Steps[:from.NextPick-w.FirstPick] {
		if _, _, err := loom.Apply(step); err != nil {
			return from, err
		}
	}
	reached := loom.Position()
	if reached.Side != from.Side || !slices.Equal(reached.Raised, from.Raised) {
		return from, fmt.Errorf("position before pick %d does not match the draft: "+
			"the draft has the shuttle at %s with raised ends %v", from.NextPick, reached.Side, reached.Raised)
	}
	return from, nil
}

// checkNotes validates one pick's notes against the materials and window.
func checkNotes(job weave.Job, notes Notes, want int) error {
	w := job.Window
	if notes.Pick != want {
		return fmt.Errorf("picks must be consecutive from pick %d: got pick %d", want, notes.Pick)
	}
	for end, color := range notes.Face {
		if end < w.Left || end > w.Right() {
			return fmt.Errorf("pick %d notes a face color for end %d outside the warp", notes.Pick, end)
		}
		if !validColor(color) {
			return fmt.Errorf("pick %d end %d has an invalid face color", notes.Pick, end)
		}
	}
	for end, mark := range notes.Marks {
		if end < w.Left || end > w.Right() {
			return fmt.Errorf("pick %d notes a mark for end %d outside the warp", notes.Pick, end)
		}
		if mark != "U" && mark != "D" {
			return fmt.Errorf("pick %d end %d has a mark that is not U or D", notes.Pick, end)
		}
	}
	return nil
}

// connection resolves the moves the derived picks must connect to: the
// given moves when present, otherwise the compiled draft's next step when
// one remains in the window, otherwise no constraint.
func connection(plan weave.Plan, w draft.Window, next int, given *Moves) (*Moves, error) {
	reachesEnd := next > w.FirstPick+w.Picks-1
	if given != nil {
		if reachesEnd {
			return nil, fmt.Errorf("the derived picks already reach the end of the window; no following pick exists")
		}
		if err := checkEnds(given.Raise, w); err != nil {
			return nil, fmt.Errorf("following pick raise: %w", err)
		}
		if err := checkEnds(given.Lower, w); err != nil {
			return nil, fmt.Errorf("following pick lower: %w", err)
		}
		for _, end := range given.Raise {
			if slices.Contains(given.Lower, end) {
				return nil, fmt.Errorf("the following pick cannot raise and lower end %d", end)
			}
		}
		return given, nil
	}
	if reachesEnd {
		return nil, nil
	}
	step := plan.Steps[next-w.FirstPick]
	return &Moves{Raise: step.Raise, Lower: step.Lower}, nil
}

// weaveRows chooses one lift per cell for each noted pick. A cell first
// narrows to the lifts that produce its required face color, then to its
// noted mark, and the last derived pick narrows once more so the following
// pick's moves stay legal. Cells left free keep their previous lift.
func weaveRows(job weave.Job, picks []Notes, from proof.Position, then *Moves) ([][]bool, error) {
	w := job.Window
	conflicts := []Conflict{}
	chosen := make([][]bool, len(picks))
	state := make([]bool, w.Width)
	for _, end := range from.Raised {
		state[end-w.Left] = true
	}
	for i, notes := range picks {
		row := make([]bool, w.Width)
		for j := 0; j < w.Width; j++ {
			end := w.Left + j
			upOK, downOK := true, true
			if color, ok := notes.Face[end]; ok {
				upOK = job.Chart.WarpAt(end) == color
				downOK = job.Chart.WeftAt(notes.Pick) == color
				if !upOK && !downOK {
					conflicts = append(conflicts, Conflict{Pick: notes.Pick, End: end, Kind: Color,
						Detail: fmt.Sprintf("face color %q matches neither warp %q nor weft %q",
							color, job.Chart.WarpAt(end), job.Chart.WeftAt(notes.Pick))})
					continue
				}
			}
			if mark, ok := notes.Marks[end]; ok {
				if (mark == "U" && !upOK) || (mark == "D" && !downOK) {
					conflicts = append(conflicts, Conflict{Pick: notes.Pick, End: end, Kind: Structure,
						Detail: fmt.Sprintf("noted %s contradicts the lift required by face color %q",
							mark, notes.Face[end])})
					continue
				}
				upOK, downOK = mark == "U", mark != "U"
			}
			if i == len(picks)-1 && then != nil {
				if need, ok := findEnd(then, end); ok {
					if (need && !upOK) || (!need && !downOK) {
						conflicts = append(conflicts, Conflict{Pick: notes.Pick, End: end, Kind: Structure,
							Detail: fmt.Sprintf("the following pick must find this end %s, but the notes keep it %s",
								liftName(need), liftName(!need))})
						continue
					}
					upOK, downOK = need, !need
				}
			}
			switch {
			case upOK && downOK:
				row[j] = state[j]
			case upOK:
				row[j] = true
			}
		}
		state = row
		chosen[i] = row
	}
	if len(conflicts) > 0 {
		return nil, &ConflictError{Conflicts: conflicts}
	}
	return chosen, nil
}

// findEnd reports the lift the following pick's moves require of an end:
// true when the end is lowered next (so it must be up), false when it is
// raised next (so it must be down).
func findEnd(then *Moves, end int) (bool, bool) {
	if slices.Contains(then.Lower, end) {
		return true, true
	}
	if slices.Contains(then.Raise, end) {
		return false, true
	}
	return false, false
}

func liftName(up bool) string {
	if up {
		return "up"
	}
	return "down"
}

func checkEnds(ends []int, w draft.Window) error {
	for i, end := range ends {
		if end < w.Left || end > w.Right() {
			return fmt.Errorf("end %d lies outside the warp", end)
		}
		if i > 0 && ends[i-1] >= end {
			return fmt.Errorf("ends must be increasing without repeats")
		}
	}
	return nil
}

func validColor(color string) bool {
	return color != "" && len(color) <= 48 && strings.TrimSpace(color) == color
}
