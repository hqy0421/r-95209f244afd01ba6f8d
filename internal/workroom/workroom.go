// Package workroom keeps a compiled job and its live loom position together.
package workroom

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"ribbonrelay/internal/proof"
	"ribbonrelay/internal/weave"
)

const MaxBatch = 64
const MaxSessions = 64

var (
	ErrMissing  = errors.New("work order not found")
	ErrCursor   = errors.New("work order cursor changed")
	ErrCapacity = errors.New("workroom is full")
)

type Status struct {
	ID         string         `json:"id"`
	Cursor     int            `json:"cursor"`
	Total      int            `json:"total"`
	Complete   bool           `json:"complete"`
	Position   proof.Position `json:"position"`
	OpenFloats []proof.Float  `json:"open_floats"`
}

type Batch struct {
	Status Status       `json:"status"`
	Steps  []weave.Step `json:"steps"`
	Proof  proof.Report `json:"proof"`
}

type Transcript struct {
	Status Status       `json:"status"`
	Offset int          `json:"offset"`
	Steps  []weave.Step `json:"steps"`
}

type order struct {
	target weave.Job
	plan   weave.Plan
	loom   *proof.Loom
	cursor int
}

type Room struct {
	mu     sync.Mutex
	orders map[string]*order
}

func New() *Room { return &Room{orders: make(map[string]*order)} }

func (r *Room) Open(target weave.Job) (Status, error) {
	plan, err := weave.Compile(target)
	if err != nil {
		return Status{}, err
	}
	loom, err := proof.New(plan.Header, target.FloatLimit)
	if err != nil {
		return Status{}, err
	}
	target.Chart.Warp = slices.Clone(target.Chart.Warp)
	target.Chart.Weft = slices.Clone(target.Chart.Weft)
	target.Chart.Rows = slices.Clone(target.Chart.Rows)

	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.orders) == MaxSessions {
		return Status{}, ErrCapacity
	}
	id := fmt.Sprintf("band-%d", len(r.orders)+1)
	o := &order{target: target, plan: plan, loom: loom}
	r.orders[id] = o
	return o.status(id), nil
}

func (r *Room) Read(id string) (Status, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o := r.orders[id]
	if o == nil {
		return Status{}, ErrMissing
	}
	return o.status(id), nil
}

func (r *Room) Advance(id string, cursor, count int) (Batch, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o := r.orders[id]
	if o == nil {
		return Batch{}, ErrMissing
	}
	if cursor != o.cursor {
		return Batch{}, fmt.Errorf("%w; current cursor is %d", ErrCursor, o.cursor)
	}
	if count < 1 || count > MaxBatch || count > len(o.plan.Steps)-cursor {
		return Batch{}, fmt.Errorf("invalid batch count or insufficient picks remaining")
	}

	candidate := o.loom.Clone()
	steps := o.plan.Steps[cursor : cursor+count]
	report := proof.Report{
		Rows: make([]proof.Row, 0, count), Differences: []proof.Difference{}, Floats: []proof.Float{},
	}
	for _, step := range steps {
		row, closed, err := candidate.Apply(step)
		if err != nil {
			return Batch{}, err
		}
		report.Rows = append(report.Rows, row)
		report.Differences = append(report.Differences, proof.Compare(o.target.Chart, o.target.Window.Left, row)...)
		report.Floats = append(report.Floats, closed...)
	}

	o.loom = candidate
	o.cursor += count
	status := o.status(id)
	if status.Complete {
		for _, span := range o.loom.OpenFloats() {
			span.Open = false
			report.Floats = append(report.Floats, span)
		}
	}
	return Batch{Status: status, Steps: copySteps(steps), Proof: report}, nil
}

func (r *Room) Transcript(id string, offset, limit int) (Transcript, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o := r.orders[id]
	if o == nil {
		return Transcript{}, ErrMissing
	}
	if offset < 0 || offset > o.cursor || limit < 1 || limit > MaxBatch {
		return Transcript{}, fmt.Errorf("invalid transcript offset or limit")
	}
	return Transcript{
		Status: o.status(id), Offset: offset,
		Steps: copySteps(o.plan.Steps[offset:min(offset+limit, o.cursor)]),
	}, nil
}

func (o *order) status(id string) Status {
	complete := o.cursor == len(o.plan.Steps)
	openFloats := []proof.Float{}
	if !complete {
		openFloats = o.loom.OpenFloats()
	}
	return Status{
		ID: id, Cursor: o.cursor, Total: len(o.plan.Steps), Complete: complete,
		Position: o.loom.Position(), OpenFloats: openFloats,
	}
}

func copySteps(steps []weave.Step) []weave.Step {
	out := make([]weave.Step, len(steps))
	for i, step := range steps {
		step.Raise = slices.Clone(step.Raise)
		step.Lower = slices.Clone(step.Lower)
		out[i] = step
	}
	return out
}
