// Package layout determines what a change of width retains and exposes.
package layout

import (
	"fmt"

	"ribbonrelay/internal/draft"
)

type Interval struct {
	First int `json:"first"`
	Last  int `json:"last"`
}

type Periods struct {
	Structure       int `json:"structure"`
	WarpColors      int `json:"warp_colors"`
	Combined        int `json:"combined"`
	Visible         int `json:"visible"`
	CompleteRepeats int `json:"complete_repeats"`
	TrailingEnds    int `json:"trailing_ends"`
	StartPhase      int `json:"start_phase"`
}

type Change struct {
	Before    draft.Window `json:"before"`
	After     draft.Window `json:"after"`
	Retained  Interval     `json:"retained"`
	Removed   []Interval   `json:"removed"`
	Added     []Interval   `json:"added"`
	OldPeriod Periods      `json:"old_period"`
	NewPeriod Periods      `json:"new_period"`
}

type column struct {
	marks string
	color string
}

func WidthChange(c draft.Chart, w draft.Window, width int, anchor string) (Change, error) {
	if err := c.Validate(); err != nil {
		return Change{}, err
	}
	if err := w.Validate(); err != nil {
		return Change{}, err
	}
	if width < 1 || width > draft.MaxWidth {
		return Change{}, fmt.Errorf("invalid target width")
	}
	next := w
	next.Width = width
	switch anchor {
	case "left":
	case "right":
		next.Left = w.Right() - width + 1
	case "center":
		// The center end is the left of the two middle ends at even widths.
		next.Left += (w.Width-1)/2 - (width-1)/2
	default:
		return Change{}, fmt.Errorf("anchor must be left, center, or right")
	}
	if err := next.Validate(); err != nil {
		return Change{}, err
	}
	oldEnds := Interval{w.Left, w.Right()}
	newEnds := Interval{next.Left, next.Right()}
	overlap := Interval{max(oldEnds.First, newEnds.First), min(oldEnds.Last, newEnds.Last)}
	return Change{
		Before:    w,
		After:     next,
		Retained:  overlap,
		Removed:   subtract(oldEnds, overlap),
		Added:     subtract(newEnds, overlap),
		OldPeriod: horizontalPeriods(c, w),
		NewPeriod: horizontalPeriods(c, next),
	}, nil
}

func subtract(whole, overlap Interval) []Interval {
	remainder := make([]Interval, 0, 2)
	if whole.First < overlap.First {
		remainder = append(remainder, Interval{whole.First, overlap.First - 1})
	}
	if whole.Last > overlap.Last {
		remainder = append(remainder, Interval{overlap.Last + 1, whole.Last})
	}
	return remainder
}

func horizontalPeriods(c draft.Chart, w draft.Window) Periods {
	stack := make([]string, len(c.Rows[0]))
	for end := range stack {
		marks := make([]byte, len(c.Rows))
		for pick, row := range c.Rows {
			marks[pick] = row[end]
		}
		stack[end] = string(marks)
	}
	structure := cycle(stack)
	colors := cycle(c.Warp)
	common := structure * colors / gcd(structure, colors)

	visibleColumns := make([]column, w.Width)
	for i := range visibleColumns {
		end := w.Left + i
		visibleColumns[i] = column{stack[draft.Wrap(end, structure)], c.WarpAt(end)}
	}
	return Periods{
		Structure: structure, WarpColors: colors, Combined: common,
		Visible:         spanPeriod(visibleColumns),
		CompleteRepeats: w.Width / common, TrailingEnds: w.Width % common,
		StartPhase: draft.Wrap(w.Left, common),
	}
}

func cycle(tile []string) int {
	for p := 1; p <= len(tile); p++ {
		if len(tile)%p == 0 && repeats(tile, p) {
			return p
		}
	}
	return len(tile)
}

func spanPeriod[T comparable](values []T) int {
	for p := 1; p <= len(values); p++ {
		if repeats(values, p) {
			return p
		}
	}
	return len(values)
}

func repeats[T comparable](values []T, period int) bool {
	for i := period; i < len(values); i++ {
		if values[i] != values[i-period] {
			return false
		}
	}
	return true
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
