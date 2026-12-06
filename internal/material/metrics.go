package material

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"ribbonrelay/internal/weave"
)

type Allowances struct {
	EndsPerCM   float64 `json:"ends_per_cm"`
	PicksPerCM  float64 `json:"picks_per_cm"`
	WarpWasteMM float64 `json:"warp_waste_mm"`
	WeftTailsMM float64 `json:"weft_tails_mm"`
	WarpTakeUp  float64 `json:"warp_take_up_pct"`
	WeftTakeUp  float64 `json:"weft_take_up_pct"`
	LongShrink  float64 `json:"length_shrink_pct"`
	CrossShrink float64 `json:"width_shrink_pct"`
	Run         int     `json:"run"`
}

type Yarn struct {
	Name       string  `json:"name"`
	Tex        float64 `json:"tex"`
	PricePerKG float64 `json:"price_per_kg"`
}

type Input struct {
	Job        weave.Job  `json:"job"`
	Allowances Allowances `json:"allowances"`
	Prices     []Yarn     `json:"yarns"`
}

type Quantity struct {
	Color  string   `json:"color"`
	Ends   int      `json:"warp_ends"`
	Picks  int      `json:"picks"`
	WarpM  float64  `json:"warp_metres"`
	WeftM  float64  `json:"weft_metres"`
	TotalM float64  `json:"total_metres"`
	Grams  *float64 `json:"grams"`
	Price  *float64 `json:"price"`
}

type Report struct {
	Run                   int        `json:"run"`
	OnLoomWidthMM         float64    `json:"on_loom_width_mm"`
	OnLoomLengthMM        float64    `json:"on_loom_length_mm"`
	FinishedWidthMM       float64    `json:"finished_width_mm"`
	FinishedLengthMM      float64    `json:"finished_length_mm"`
	Metres                float64    `json:"metres"`
	KnownGrams            float64    `json:"known_grams"`
	KnownCost             float64    `json:"known_cost"`
	MissingSpecifications []string   `json:"missing_specifications"`
	Materials             []Quantity `json:"materials"`
}

func checkNumber(name string, value, low, high float64) error {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < low || value > high {
		return fmt.Errorf("%s must be between %g and %g", name, low, high)
	}
	return nil
}

func checkAllowances(input Allowances) error {
	items := []struct {
		name      string
		amount    float64
		low, high float64
	}{
		{"ends_per_cm", input.EndsPerCM, .1, 150},
		{"picks_per_cm", input.PicksPerCM, .1, 150},
		{"warp_waste_mm", input.WarpWasteMM, 0, 10000},
		{"weft_tails_mm", input.WeftTailsMM, 0, 2000},
		{"warp_take_up_pct", input.WarpTakeUp, 0, 65},
		{"weft_take_up_pct", input.WeftTakeUp, 0, 65},
		{"length_shrink_pct", input.LongShrink, 0, 65},
		{"width_shrink_pct", input.CrossShrink, 0, 65},
	}
	for _, item := range items {
		if err := checkNumber(item.name, item.amount, item.low, item.high); err != nil {
			return err
		}
	}
	if input.Run <= 0 || input.Run > 1000 {
		return fmt.Errorf("run must be between 1 and 1000 bands")
	}
	return nil
}

func pricesFor(input []Yarn) (map[string]Yarn, error) {
	if len(input) > 64 {
		return nil, fmt.Errorf("at most 64 yarn specifications may be supplied")
	}
	result := make(map[string]Yarn, len(input))
	for _, yarn := range input {
		key := strings.TrimSpace(yarn.Name)
		if key == "" || len(key) > 48 {
			return nil, fmt.Errorf("a yarn specification needs a color name")
		}
		if _, duplicate := result[key]; duplicate {
			return nil, fmt.Errorf("yarn %q has two specifications", key)
		}
		if err := checkNumber("tex", yarn.Tex, .1, 100000); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		if err := checkNumber("price_per_kg", yarn.PricePerKG, 0, 1000000); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		result[key] = yarn
	}
	return result, nil
}

func Estimate(input Input) (Report, error) {
	if err := checkAllowances(input.Allowances); err != nil {
		return Report{}, err
	}
	prices, err := pricesFor(input.Prices)
	if err != nil {
		return Report{}, err
	}
	plan, err := weave.Compile(input.Job)
	if err != nil {
		return Report{}, err
	}
	model := input.Allowances
	length := float64(input.Job.Window.Picks) * 10 / model.PicksPerCM
	width := float64(input.Job.Window.Width) * 10 / model.EndsPerCM
	endLength := (length*(1+model.WarpTakeUp/100) + model.WarpWasteMM) / 1000
	pickLength := (width*(1+model.WeftTakeUp/100) + 2*model.WeftTailsMM) / 1000
	materials := map[string]*Quantity{}
	for _, color := range plan.Header.Warp {
		if materials[color] == nil {
			materials[color] = &Quantity{Color: color}
		}
		materials[color].Ends++
	}
	for _, pick := range plan.Steps {
		if materials[pick.Weft] == nil {
			materials[pick.Weft] = &Quantity{Color: pick.Weft}
		}
		materials[pick.Weft].Picks++
	}
	report := Report{Run: model.Run, OnLoomWidthMM: width, OnLoomLengthMM: length,
		FinishedWidthMM: width * (1 - model.CrossShrink/100), FinishedLengthMM: length * (1 - model.LongShrink/100),
		Materials: []Quantity{}, MissingSpecifications: []string{}}
	for key, entry := range materials {
		entry.WarpM = endLength * float64(entry.Ends*model.Run)
		entry.WeftM = pickLength * float64(entry.Picks*model.Run)
		entry.TotalM = entry.WarpM + entry.WeftM
		if yarn, exists := prices[key]; exists {
			grams := yarn.Tex * entry.TotalM / 1000
			cost := grams * yarn.PricePerKG / 1000
			entry.Grams, entry.Price = &grams, &cost
		} else {
			report.MissingSpecifications = append(report.MissingSpecifications, key)
		}
		report.Materials = append(report.Materials, *entry)
	}
	sort.Strings(report.MissingSpecifications)
	sort.Slice(report.Materials, func(i, j int) bool { return report.Materials[i].Color < report.Materials[j].Color })
	for _, row := range report.Materials {
		report.Metres += row.TotalM
		if row.Grams != nil {
			report.KnownGrams += *row.Grams
			report.KnownCost += *row.Price
		}
	}
	return report, nil
}
