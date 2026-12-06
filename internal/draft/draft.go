// Package draft defines the repeating material and interlacement chart.
package draft

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	MaxWidth      = 256
	MaxPicks      = 512
	MaxTile       = 32
	MaxCoordinate = 1_000_000
)

type Chart struct {
	Warp []string `json:"warp"`
	Weft []string `json:"weft"`
	Rows []string `json:"rows"`
}

type Window struct {
	Left      int `json:"left"`
	Width     int `json:"width"`
	FirstPick int `json:"first_pick"`
	Picks     int `json:"picks"`
}

type Cell struct {
	Raised bool   `json:"raised"`
	Color  string `json:"color"`
}

func (w Window) Right() int { return w.Left + w.Width - 1 }

func (w Window) Validate() error {
	switch {
	case w.Left < -MaxCoordinate || w.Left > MaxCoordinate:
		return fmt.Errorf("left end lies outside the coordinate range")
	case w.Width < 1 || w.Width > MaxWidth || w.Right() > MaxCoordinate:
		return fmt.Errorf("invalid warp width or right end")
	case w.FirstPick < -MaxCoordinate || w.FirstPick > MaxCoordinate:
		return fmt.Errorf("first pick lies outside the coordinate range")
	case w.Picks < 1 || w.Picks > MaxPicks || w.FirstPick+w.Picks-1 > MaxCoordinate:
		return fmt.Errorf("invalid number of picks or last pick")
	}
	return nil
}

func (c Chart) Validate() error {
	if err := validateColors("warp", c.Warp); err != nil {
		return err
	}
	if err := validateColors("weft", c.Weft); err != nil {
		return err
	}
	if len(c.Rows) < 1 || len(c.Rows) > MaxTile || len(c.Rows[0]) < 1 || len(c.Rows[0]) > MaxTile {
		return fmt.Errorf("interlacement tile must be between 1x1 and %dx%d", MaxTile, MaxTile)
	}
	width := len(c.Rows[0])
	for row, marks := range c.Rows {
		if len(marks) != width || strings.Trim(marks, "UD") != "" {
			return fmt.Errorf("interlacement row %d must contain %d U/D marks", row, width)
		}
	}
	return nil
}

func validateColors(axis string, colors []string) error {
	if len(colors) < 1 || len(colors) > MaxTile {
		return fmt.Errorf("%s must have 1 to %d colors", axis, MaxTile)
	}
	for i, name := range colors {
		if !utf8.ValidString(name) || len(name) > 48 || strings.TrimSpace(name) != name || name == "" {
			return fmt.Errorf("%s color %d must have a nonblank name of at most 48 bytes", axis, i)
		}
	}
	return nil
}

func Wrap(n, period int) int {
	index := n % period
	if index < 0 {
		return index + period
	}
	return index
}

func (c Chart) WarpAt(end int) string  { return c.Warp[Wrap(end, len(c.Warp))] }
func (c Chart) WeftAt(pick int) string { return c.Weft[Wrap(pick, len(c.Weft))] }

func (c Chart) LiftAt(pick, end int) bool {
	row := c.Rows[Wrap(pick, len(c.Rows))]
	return row[Wrap(end, len(row))] == 'U'
}

func (c Chart) FaceAt(pick, end int) Cell {
	if c.LiftAt(pick, end) {
		return Cell{Raised: true, Color: c.WarpAt(end)}
	}
	return Cell{Color: c.WeftAt(pick)}
}
