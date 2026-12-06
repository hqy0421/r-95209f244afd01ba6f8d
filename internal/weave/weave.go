// Package weave compiles interlacement into incremental operations.
package weave

import (
	"fmt"

	"ribbonrelay/internal/draft"
)

type Side string

const (
	Left  Side = "left"
	Right Side = "right"
)

func (s Side) Valid() bool { return s == Left || s == Right }

func (s Side) Opposite() Side {
	if s == Left {
		return Right
	}
	return Left
}

type Job struct {
	Chart      draft.Chart  `json:"chart"`
	Window     draft.Window `json:"window"`
	StartSide  Side         `json:"start_side"`
	FloatLimit int          `json:"float_limit"`
}

type Header struct {
	Window    draft.Window `json:"window"`
	Warp      []string     `json:"warp"`
	StartSide Side         `json:"start_side"`
}

type Step struct {
	Pick  int    `json:"pick"`
	Raise []int  `json:"raise"`
	Lower []int  `json:"lower"`
	From  Side   `json:"from"`
	To    Side   `json:"to"`
	Weft  string `json:"weft"`
}

type Plan struct {
	Header Header `json:"header"`
	Steps  []Step `json:"steps"`
}

func (j Job) Validate() error {
	if err := j.Chart.Validate(); err != nil {
		return err
	}
	if err := j.Window.Validate(); err != nil {
		return err
	}
	if !j.StartSide.Valid() {
		return fmt.Errorf("start_side must be left or right")
	}
	return ValidateFloatLimit(j.FloatLimit)
}

func ValidateFloatLimit(limit int) error {
	if limit < 1 || limit > draft.MaxPicks {
		return fmt.Errorf("float_limit must be between 1 and %d", draft.MaxPicks)
	}
	return nil
}

func Compile(job Job) (Plan, error) {
	if err := job.Validate(); err != nil {
		return Plan{}, err
	}
	w := job.Window
	warp := make([]string, w.Width)
	for i := range warp {
		warp[i] = job.Chart.WarpAt(w.Left + i)
	}

	plan := Plan{
		Header: Header{Window: w, Warp: warp, StartSide: job.StartSide},
		Steps:  make([]Step, 0, w.Picks),
	}
	raised := make([]bool, w.Width)
	side := job.StartSide
	for pick := w.FirstPick; pick < w.FirstPick+w.Picks; pick++ {
		step := Step{
			Pick: pick, From: side, To: side.Opposite(), Weft: job.Chart.WeftAt(pick),
			Raise: []int{}, Lower: []int{},
		}
		for i, wasRaised := range raised {
			end := w.Left + i
			isRaised := job.Chart.LiftAt(pick, end)
			switch {
			case isRaised && !wasRaised:
				step.Raise = append(step.Raise, end)
			case !isRaised && wasRaised:
				step.Lower = append(step.Lower, end)
			}
			raised[i] = isRaised
		}
		plan.Steps = append(plan.Steps, step)
		side = step.To
	}
	return plan, nil
}
