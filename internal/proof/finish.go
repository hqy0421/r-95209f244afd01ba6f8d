package proof

import (
	"fmt"
	"sort"

	"ribbonrelay/internal/weave"
)

type Region struct {
	Left  int `json:"left"`
	Right int `json:"right"`
	First int `json:"first_pick"`
	Last  int `json:"last_pick"`
}

type FinishRequest struct {
	Job   weave.Job `json:"job"`
	Range *Region   `json:"range"`
}

type DyeBalance struct {
	Color string `json:"color"`
	Warp  int    `json:"warp_cells"`
	Weft  int    `json:"weft_cells"`
	Total int    `json:"total_cells"`
}

type Strip struct {
	Coord   int `json:"coordinate"`
	Top     int `json:"warp_on_face"`
	Changes int `json:"face_changes"`
}

type FinishReport struct {
	Range      Region       `json:"range"`
	Total      int          `json:"total_cells"`
	Raised     int          `json:"warp_on_face"`
	Colors     []DyeBalance `json:"colors"`
	Across     []Strip      `json:"across"`
	Along      []Strip      `json:"along"`
	PeakAcross Strip        `json:"peak_across"`
	PeakAlong  Strip        `json:"peak_along"`
}

func Finish(input FinishRequest) (FinishReport, error) {
	plan, err := weave.Compile(input.Job)
	if err != nil {
		return FinishReport{}, err
	}
	window := input.Job.Window
	last := window.FirstPick + window.Picks - 1
	cut := Region{Left: window.Left, Right: window.Right(), First: window.FirstPick, Last: last}
	if input.Range != nil {
		cut = *input.Range
	}
	if cut.Left < window.Left || cut.Right > window.Right() || cut.Right < cut.Left ||
		cut.First < window.FirstPick || cut.Last > last || cut.Last < cut.First {
		return FinishReport{}, fmt.Errorf("finish region does not fit inside the draft")
	}
	replayed, err := Inspect(input.Job, plan)
	if err != nil {
		return FinishReport{}, err
	}
	count := (cut.Right - cut.Left + 1) * (cut.Last - cut.First + 1)
	result := FinishReport{Range: cut, Total: count, Colors: []DyeBalance{},
		Across: make([]Strip, cut.Last-cut.First+1), Along: make([]Strip, cut.Right-cut.Left+1)}
	dyes := map[string]*DyeBalance{}
	previous := make([]bool, len(result.Along))
	for dx := range result.Along {
		result.Along[dx].Coord = cut.Left + dx
	}
	for dy, selected := range replayed.Rows[cut.First-window.FirstPick : cut.Last-window.FirstPick+1] {
		result.Across[dy].Coord = selected.Pick
		left := false
		for dx, cell := range selected.Cells[cut.Left-window.Left : cut.Right-window.Left+1] {
			entry := dyes[cell.Color]
			if entry == nil {
				entry = &DyeBalance{Color: cell.Color}
				dyes[cell.Color] = entry
			}
			entry.Total++
			if cell.Raised {
				result.Raised++
				entry.Warp++
				result.Across[dy].Top++
				result.Along[dx].Top++
			} else {
				entry.Weft++
			}
			if dx > 0 && cell.Raised != left {
				result.Across[dy].Changes++
			}
			if dy > 0 && cell.Raised != previous[dx] {
				result.Along[dx].Changes++
			}
			left = cell.Raised
			previous[dx] = cell.Raised
		}
	}
	for _, entry := range dyes {
		result.Colors = append(result.Colors, *entry)
	}
	sort.Slice(result.Colors, func(i, j int) bool {
		a, b := result.Colors[i], result.Colors[j]
		if a.Total != b.Total {
			return a.Total > b.Total
		}
		return a.Color < b.Color
	})
	result.PeakAcross = busiest(result.Across)
	result.PeakAlong = busiest(result.Along)
	return result, nil
}

func busiest(strips []Strip) Strip {
	best := strips[0]
	for _, entry := range strips[1:] {
		if entry.Changes > best.Changes {
			best = entry
		}
	}
	return best
}
