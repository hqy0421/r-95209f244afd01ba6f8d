package catalog

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxFile = 8 << 20

type Store struct {
	mu    sync.Mutex
	file  string
	cards map[string]Card
}

type document struct {
	Schema int    `json:"schema"`
	Cards  []Card `json:"cards"`
}

func Open(path string) (*Store, error) {
	result := &Store{file: path, cards: make(map[string]Card)}
	if path == "" {
		return result, nil
	}
	handle, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	defer handle.Close()
	raw, err := io.ReadAll(io.LimitReader(handle, maxFile+1))
	if err != nil || len(raw) > maxFile {
		return nil, fmt.Errorf("cannot read complete catalog")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var found document
	if err := decoder.Decode(&found); err != nil {
		return nil, fmt.Errorf("invalid catalog: %w", err)
	}
	if decoder.Decode(new(json.RawMessage)) != io.EOF || found.Schema != 1 || len(found.Cards) > maxEntries {
		return nil, fmt.Errorf("invalid draft catalog format")
	}
	for _, card := range found.Cards {
		if err := validateStored(card); err != nil {
			return nil, fmt.Errorf("catalog card %q: %w", card.ID, err)
		}
		if _, existed := result.cards[card.ID]; existed {
			return nil, fmt.Errorf("duplicate draft card %s", card.ID)
		}
		result.cards[card.ID] = card
	}
	return result, nil
}

func validateStored(card Card) error {
	if !cardID.MatchString(card.ID) || card.Version < len(card.Revisions) ||
		len(card.Revisions) == 0 || len(card.Revisions) > maxRevisions {
		return fmt.Errorf("invalid card identifier or revisions")
	}
	if _, err := cleanMetadata(card.Meta); err != nil {
		return err
	}
	start, err := time.Parse(time.RFC3339Nano, card.Created)
	if err != nil {
		return err
	}
	updated, err := time.Parse(time.RFC3339Nano, card.Updated)
	if err != nil || updated.Before(start) {
		return fmt.Errorf("invalid card time")
	}
	prior := start
	for index, revision := range card.Revisions {
		seen, err := time.Parse(time.RFC3339Nano, revision.At)
		if err != nil || seen.Before(prior) || seen.After(updated) || revision.Number != index+1 {
			return fmt.Errorf("invalid revision number or time")
		}
		if _, err := cleanText(revision.Change, "revision note", 160, false); err != nil {
			return err
		}
		if err := revision.Job.Validate(); err != nil {
			return err
		}
		prior = seen
	}
	return nil
}

func save(path string, raw []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".drafts-")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err = temp.Write(raw); err == nil {
		err = temp.Sync()
	}
	closeErr := temp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(temp.Name(), path)
}

func (s *Store) commit(card Card) error {
	if s.file != "" {
		pending := document{Schema: 1, Cards: make([]Card, 0, len(s.cards)+1)}
		for id, item := range s.cards {
			if id != card.ID {
				pending.Cards = append(pending.Cards, item)
			}
		}
		pending.Cards = append(pending.Cards, card)
		sort.Slice(pending.Cards, func(i, j int) bool { return pending.Cards[i].ID < pending.Cards[j].ID })
		raw, err := json.Marshal(pending)
		if err != nil {
			return fmt.Errorf("%w: cannot encode draft cards", ErrIO)
		}
		if len(raw) > maxFile {
			return ErrFull
		}
		if err := save(s.file, raw); err != nil {
			return fmt.Errorf("%w: cannot persist draft cards", ErrIO)
		}
	}
	s.cards[card.ID] = card
	return nil
}

func (s *Store) Add(input Create) (Card, error) {
	meta, err := cleanMetadata(input.Metadata)
	if err != nil {
		return Card{}, err
	}
	note, err := cleanText(input.Change, "revision note", 160, false)
	if err != nil {
		return Card{}, err
	}
	if err := input.Job.Validate(); err != nil {
		return Card{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.cards) >= maxEntries {
		return Card{}, ErrFull
	}
	var entropy [10]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return Card{}, ErrIO
	}
	id := "draft-" + hex.EncodeToString(entropy[:])
	if _, existed := s.cards[id]; existed {
		return Card{}, ErrConflict
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	card := Card{ID: id, Version: 1, Meta: meta, Created: now, Updated: now,
		Revisions: []Revision{{Number: 1, At: now, Job: cloneJob(input.Job), Change: note}}}
	if err := s.commit(card); err != nil {
		return Card{}, err
	}
	return copyCard(card), nil
}

func (s *Store) Read(id string) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	card, ok := s.cards[id]
	if !ok {
		return Card{}, ErrMissing
	}
	return copyCard(card), nil
}

func (s *Store) change(id string, version int, apply func(*Card) error) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prior, ok := s.cards[id]
	if !ok {
		return Card{}, ErrMissing
	}
	if version != prior.Version {
		return Card{}, ErrConflict
	}
	next := copyCard(prior)
	next.Version++
	if now := time.Now().UTC().Format(time.RFC3339Nano); compareTime(now, next.Updated) >= 0 {
		next.Updated = now
	}
	if err := apply(&next); err != nil {
		return Card{}, err
	}
	if err := s.commit(next); err != nil {
		return Card{}, err
	}
	return copyCard(next), nil
}

func compareTime(x, y string) int {
	a, _ := time.Parse(time.RFC3339Nano, x)
	b, _ := time.Parse(time.RFC3339Nano, y)
	return a.Compare(b)
}

func (s *Store) Revise(id string, input Amend) (Card, error) {
	note, err := cleanText(input.Change, "revision note", 160, true)
	if err != nil {
		return Card{}, err
	}
	if err := input.Job.Validate(); err != nil {
		return Card{}, err
	}
	return s.change(id, input.Version, func(card *Card) error {
		if card.Archived {
			return fmt.Errorf("restore the draft card before adding a revision")
		}
		if len(card.Revisions) >= maxRevisions {
			return ErrFull
		}
		card.Revisions = append(card.Revisions, Revision{
			Number: len(card.Revisions) + 1, At: card.Updated, Job: cloneJob(input.Job), Change: note,
		})
		return nil
	})
}

func (s *Store) Edit(id string, input Edit) (Card, error) {
	meta, err := cleanMetadata(input.Metadata)
	if err != nil {
		return Card{}, err
	}
	return s.change(id, input.Version, func(card *Card) error {
		card.Meta = meta
		card.Archived = input.Archived
		return nil
	})
}

func (s *Store) List(query Query) ([]Summary, error) {
	text, err := cleanText(query.Text, "search text", 80, false)
	if err != nil {
		return nil, err
	}
	tag, err := cleanText(query.Tag, "label", 24, false)
	if err != nil {
		return nil, err
	}
	if query.View != "" && query.View != "all" && query.View != "archived" {
		return nil, fmt.Errorf("view must be all or archived")
	}
	text, tag = strings.ToLower(text), strings.ToLower(tag)
	s.mu.Lock()
	defer s.mu.Unlock()
	result := []Summary{}
	for _, row := range s.cards {
		if query.View != "all" && row.Archived != (query.View == "archived") {
			continue
		}
		if tag != "" && !slices.Contains(row.Meta.Tags, tag) {
			continue
		}
		searchable := strings.ToLower(row.Meta.Name + " " + row.Meta.Maker + " " + row.Meta.Note + " " + strings.Join(row.Meta.Tags, " "))
		if text == "" || strings.Contains(searchable, text) {
			result = append(result, row.summary())
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if value := compareTime(result[i].Updated, result[j].Updated); value != 0 {
			return value > 0
		}
		return result[i].ID < result[j].ID
	})
	return result, nil
}
