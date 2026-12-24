package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type Delivery struct {
	IconIncluded bool   `json:"iconIncluded,omitempty"`
	Name         string `json:"name"`
	Error        string `json:"error,omitempty"`
}

type Result struct {
	At    time.Time  `json:"at"`
	Label string     `json:"label"`
	Items []Delivery `json:"items,omitempty"`
}

func (s *Store) Latest() *Result {
	var out Result
	data, err := os.ReadFile(filepath.Join(s.dir, "latest.json"))
	if err != nil || json.Unmarshal(data, &out) != nil {
		return nil
	}
	return &out
}

func (s *Store) SaveLatest(r Result) error { return s.write("latest.json", r) }
