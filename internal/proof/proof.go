// Package proof interprets actual steps independently of the compiler.
package proof

import (
	"fmt"
	"slices"
	"strings"

	"ribbonrelay/internal/draft"
	"ribbonrelay/internal/weave"
)

type Row struct {
	Pick  int          `json:"pick"`
	Cells []draft.Cell `json:"cells"`
}

type Float struct {
	End       int    `json:"end"`
	FirstPick int    `json:"first_pick"`
	LastPick  int    `json:"last_pick"`
	Face      string `json:"face"`
	Open      bool   `json:"open"`
}

type Difference struct {
	Pick     int        `json:"pick"`
	End      int        `json:"end"`
	Expected draft.Cell `json:"expected"`
	Actual   draft.Cell `json:"actual"`
}

type Report struct {
	Rows        []Row        `json:"rows"`
	Differences []Difference `json:"differences"`
	Floats      []Float      `json:"floats"`
}

type Position struct {
	NextPick int        `json:"next_pick"`
	Side     weave.Side `json:"side"`
	Raised   []int      `json:"raised"`
}

type track struct {
	raised bool
	first  int
}

type Loom struct {
	header weave.Header
	limit  int
	next   int
	side   weave.Side
	lifted []bool
	tracks []track
}

func New(header weave.Header, limit int) (*Loom, error) {
	if err := header.Window.Validate(); err != nil {
		return nil, err
	}
	if err := weave.ValidateFloatLimit(limit); err != nil {
		return nil, err
	}
	if !header.StartSide.Valid() || len(header.Warp) != header.Window.Width {
		return nil, fmt.Errorf("plan header has invalid start side or warp count")
	}
	for _, color := range header.Warp {
		if !validMaterial(color) {
			return nil, fmt.Errorf("plan header has invalid warp color")
		}
	}
	header.Warp = slices.Clone(header.Warp)
	return &Loom{
		header: header, limit: limit, next: header.Window.FirstPick, side: header.StartSide,
		lifted: make([]bool, header.Window.Width), tracks: make([]track, header.Window.Width),
	}, nil
}

func validMaterial(color string) bool {
	return color != "" && len(color) <= 48 && strings.TrimSpace(color) == color
}

func (l *Loom) Clone() *Loom {
	copyOfLoom := *l
	copyOfLoom.lifted = slices.Clone(l.lifted)
	copyOfLoom.tracks = slices.Clone(l.tracks)
	return &copyOfLoom
}

func (l *Loom) Position() Position {
	pos := Position{NextPick: l.next, Side: l.side, Raised: []int{}}
	for i, raised := range l.lifted {
		if raised {
			pos.Raised = append(pos.Raised, l.header.Window.Left+i)
		}
	}
	return pos
}

func (l *Loom) Apply(step weave.Step) (Row, []Float, error) {
	window := l.header.Window
	if step.Pick != l.next || step.Pick >= window.FirstPick+window.Picks {
		return Row{}, nil, fmt.Errorf("unexpected pick %d; next pick is %d", step.Pick, l.next)
	}
	if step.From != l.side || step.To != l.side.Opposite() {
		return Row{}, nil, fmt.Errorf("pick %d must cross from %s to %s", step.Pick, l.side, l.side.Opposite())
	}
	if !validMaterial(step.Weft) {
		return Row{}, nil, fmt.Errorf("pick %d has an invalid weft color", step.Pick)
	}
	if err := l.checkMoves(step.Raise, true); err != nil {
		return Row{}, nil, err
	}
	if err := l.checkMoves(step.Lower, false); err != nil {
		return Row{}, nil, err
	}
	for _, end := range step.Raise {
		l.lifted[end-window.Left] = true
	}
	for _, end := range step.Lower {
		l.lifted[end-window.Left] = false
	}

	row := Row{Pick: step.Pick, Cells: make([]draft.Cell, window.Width)}
	closed := []Float{}
	for i, raised := range l.lifted {
		color := step.Weft
		if raised {
			color = l.header.Warp[i]
		}
		row.Cells[i] = draft.Cell{Raised: raised, Color: color}
		previous := l.tracks[i]
		if step.Pick == window.FirstPick {
			l.tracks[i] = track{raised: raised, first: step.Pick}
		} else if previous.raised != raised {
			if step.Pick-previous.first > l.limit {
				closed = append(closed, l.makeFloat(i, step.Pick-1, false))
			}
			l.tracks[i] = track{raised: raised, first: step.Pick}
		}
	}
	l.next++
	l.side = step.To
	return row, closed, nil
}

func (l *Loom) checkMoves(ends []int, raise bool) error {
	left := l.header.Window.Left
	right := l.header.Window.Right()
	for i, end := range ends {
		if end < left || end > right {
			return fmt.Errorf("pick %d references end %d outside the warp", l.next, end)
		}
		if i > 0 && ends[i-1] >= end {
			return fmt.Errorf("pick %d has unordered or repeated warp ends", l.next)
		}
		if l.lifted[end-left] == raise {
			return fmt.Errorf("pick %d moves end %d to its current position", l.next, end)
		}
	}
	return nil
}

func (l *Loom) OpenFloats() []Float {
	out := []Float{}
	if l.next == l.header.Window.FirstPick {
		return out
	}
	for i, span := range l.tracks {
		if l.next-span.first > l.limit {
			out = append(out, l.makeFloat(i, l.next-1, true))
		}
	}
	return out
}

func (l *Loom) makeFloat(i, last int, open bool) Float {
	span := l.tracks[i]
	face := "back"
	if span.raised {
		face = "front"
	}
	return Float{End: l.header.Window.Left + i, FirstPick: span.first, LastPick: last, Face: face, Open: open}
}

func Compare(chart draft.Chart, left int, row Row) []Difference {
	out := []Difference{}
	for i, cell := range row.Cells {
		end := left + i
		expected := chart.FaceAt(row.Pick, end)
		if cell != expected {
			out = append(out, Difference{Pick: row.Pick, End: end, Expected: expected, Actual: cell})
		}
	}
	return out
}

func Inspect(target weave.Job, observed weave.Plan) (Report, error) {
	if err := target.Validate(); err != nil {
		return Report{}, err
	}
	if observed.Header.Window != target.Window || len(observed.Steps) != target.Window.Picks {
		return Report{}, fmt.Errorf("observed plan must cover exactly the target window")
	}
	loom, err := New(observed.Header, target.FloatLimit)
	if err != nil {
		return Report{}, err
	}
	report := Report{Rows: make([]Row, 0, target.Window.Picks), Differences: []Difference{}, Floats: []Float{}}
	for _, step := range observed.Steps {
		row, closed, err := loom.Apply(step)
		if err != nil {
			return Report{}, err
		}
		report.Rows = append(report.Rows, row)
		report.Differences = append(report.Differences, Compare(target.Chart, target.Window.Left, row)...)
		report.Floats = append(report.Floats, closed...)
	}
	for _, span := range loom.OpenFloats() {
		span.Open = false
		report.Floats = append(report.Floats, span)
	}
	return report, nil
}
