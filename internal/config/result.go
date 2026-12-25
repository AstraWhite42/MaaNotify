package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

const HistoryLimit = 30

type Delivery struct {
	Provider     string `json:"provider,omitempty"`
	DurationMS   int64  `json:"durationMs"`
	IconIncluded bool   `json:"iconIncluded,omitempty"`
	Name         string `json:"name"`
	Error        string `json:"error,omitempty"`
}

type Result struct {
	Kind       string     `json:"kind,omitempty"`
	Title      string     `json:"title,omitempty"`
	Body       string     `json:"body,omitempty"`
	Instance   string     `json:"instance,omitempty"`
	Port       int        `json:"port,omitempty"`
	AutoPort   bool       `json:"autoPort,omitempty"`
	Rule       string     `json:"rule,omitempty"`
	Skipped    bool       `json:"skipped,omitempty"`
	DurationMS int64      `json:"durationMs"`
	At         time.Time  `json:"at"`
	Label      string     `json:"label"`
	Items      []Delivery `json:"items,omitempty"`
}

// Keep the newest result at the top level so single-record files work unchanged.
type historyFile struct {
	Result
	Previous []Result `json:"previous,omitempty"`
}

func (s *Store) History() ([]Result, error) {
	var h historyFile
	data, err := os.ReadFile(filepath.Join(s.dir, "latest.json"))
	if errors.Is(err, os.ErrNotExist) {
		return []Result{}, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(data, &h) != nil || h.Label == "" {
		return nil, errors.New("发送历史格式无效")
	}
	return append([]Result{h.Result}, h.Previous...), nil
}

func (s *Store) Latest() *Result {
	rows, err := s.History()
	if err != nil || len(rows) == 0 {
		return nil
	}
	return &rows[0]
}

// Each MXU launch is a separate process. Lock a stable file across the
// read-modify-rename cycle. Closing it releases the lock even on process exit.
func (s *Store) editHistory(update func() error) error {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(s.dir, "history.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := lockHistory(f); err != nil {
		return err
	}
	return update()
}

func (s *Store) SaveLatest(r Result) error {
	if r.At.IsZero() {
		r.At = time.Now()
	}
	// Only cap the local preview, never the notification itself.
	if len(r.Body) > 4096 {
		text := []rune(r.Body)
		if len(text) > 4096 {
			r.Body = string(text[:4096]) + "…"
		}
	}
	return s.editHistory(func() error {
		rows, err := s.History()
		if err != nil {
			return err
		}
		return s.write("latest.json", historyFile{r, rows[:min(len(rows), HistoryLimit-1)]})
	})
}

func (s *Store) ClearHistory() error {
	return s.editHistory(func() error {
		err := os.Remove(filepath.Join(s.dir, "latest.json"))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	})
}
