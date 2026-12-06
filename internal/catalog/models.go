package catalog

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ribbonrelay/internal/weave"
)

const maxEntries = 120
const maxRevisions = 20

var ErrMissing = errors.New("draft card not found")
var ErrConflict = errors.New("draft card changed")
var ErrFull = errors.New("draft catalog is full")
var ErrIO = errors.New("draft catalog storage failed")

var cardID = regexp.MustCompile("^draft-[0-9a-f]{20}$")

type Metadata struct {
	Name  string   `json:"name"`
	Maker string   `json:"maker"`
	Note  string   `json:"note"`
	Tags  []string `json:"tags"`
}

type Revision struct {
	Number int       `json:"number"`
	At     string    `json:"at"`
	Job    weave.Job `json:"job"`
	Change string    `json:"change"`
}

type Card struct {
	ID        string     `json:"id"`
	Version   int        `json:"version"`
	Created   string     `json:"created"`
	Updated   string     `json:"updated"`
	Archived  bool       `json:"archived"`
	Meta      Metadata   `json:"metadata"`
	Revisions []Revision `json:"revisions"`
}

type Summary struct {
	ID       string   `json:"id"`
	Version  int      `json:"version"`
	Updated  string   `json:"updated"`
	Archived bool     `json:"archived"`
	Meta     Metadata `json:"metadata"`
	Latest   int      `json:"latest"`
	WarpEnds int      `json:"warp_ends"`
	Picks    int      `json:"picks"`
}

type Create struct {
	Metadata Metadata  `json:"metadata"`
	Job      weave.Job `json:"job"`
	Change   string    `json:"change"`
}

type Amend struct {
	Version int       `json:"version"`
	Job     weave.Job `json:"job"`
	Change  string    `json:"change"`
}

type Edit struct {
	Version  int      `json:"version"`
	Metadata Metadata `json:"metadata"`
	Archived bool     `json:"archived"`
}

type Query struct {
	Text string
	Tag  string
	View string
}

func cleanText(value, label string, limit int, required bool) (string, error) {
	value = strings.TrimSpace(value)
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > limit || required && value == "" {
		return "", fmt.Errorf("%s must contain %d characters or fewer", label, limit)
	}
	for _, character := range value {
		if unicode.IsControl(character) {
			return "", fmt.Errorf("%s must remain on one line", label)
		}
	}
	return value, nil
}

func cleanMetadata(value Metadata) (Metadata, error) {
	name, err := cleanText(value.Name, "name", 72, true)
	if err != nil {
		return Metadata{}, err
	}
	maker, err := cleanText(value.Maker, "maker", 60, true)
	if err != nil {
		return Metadata{}, err
	}
	note, err := cleanText(value.Note, "note", 200, false)
	if err != nil {
		return Metadata{}, err
	}
	if len(value.Tags) > 8 {
		return Metadata{}, fmt.Errorf("at most eight labels fit a draft card")
	}
	tags := make([]string, 0, len(value.Tags))
	for _, tag := range value.Tags {
		tag, err = cleanText(tag, "label", 24, true)
		if err != nil {
			return Metadata{}, err
		}
		tag = strings.ToLower(tag)
		if !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	return Metadata{Name: name, Maker: maker, Note: note, Tags: tags}, nil
}

func cloneJob(job weave.Job) weave.Job {
	job.Chart.Warp = slices.Clone(job.Chart.Warp)
	job.Chart.Weft = slices.Clone(job.Chart.Weft)
	job.Chart.Rows = slices.Clone(job.Chart.Rows)
	return job
}

func copyCard(source Card) Card {
	card := source
	card.Meta.Tags = slices.Clone(source.Meta.Tags)
	card.Revisions = make([]Revision, len(source.Revisions))
	for i, revision := range source.Revisions {
		revision.Job = cloneJob(revision.Job)
		card.Revisions[i] = revision
	}
	return card
}

func (card Card) summary() Summary {
	current := card.Revisions[len(card.Revisions)-1]
	meta := card.Meta
	meta.Tags = slices.Clone(meta.Tags)
	return Summary{ID: card.ID, Version: card.Version, Updated: card.Updated, Archived: card.Archived,
		Meta: meta, Latest: current.Number, WarpEnds: current.Job.Window.Width, Picks: current.Job.Window.Picks}
}
