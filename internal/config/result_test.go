package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestHistoryRetention(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	path := filepath.Join(dir, "latest.json")
	if err := os.WriteFile(path, []byte(`{"label":"旧记录","at":"2026-01-01T01:02:03Z","items":[{"name":"Bark"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= HistoryLimit+1; i++ {
		if err := s.SaveLatest(Result{Label: fmt.Sprint(i), Body: strings.Repeat("字", 4300)}); err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			rows, err := s.History()
			if err != nil || len(rows) != 2 || rows[1].Label != "旧记录" || rows[1].Items[0].Name != "Bark" {
				t.Fatal(err)
			}
		}
	}
	rows, err := s.History()
	if err != nil || len(rows) != HistoryLimit || rows[0].Label != fmt.Sprint(HistoryLimit+1) || rows[HistoryLimit-1].Label != "2" || len([]rune(rows[0].Body)) != 4097 {
		t.Fatal(err)
	}
	if err := s.ClearHistory(); err != nil || s.Latest() != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if s.SaveLatest(Result{Label: "new"}) == nil {
		t.Fatal("silently overwrote unreadable history")
	}
	if err := s.ClearHistory(); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentHistoryWriters(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			if err := New(dir).SaveLatest(Result{Label: fmt.Sprint(i)}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	rows, err := New(dir).History()
	if err != nil || len(rows) != 12 {
		t.Fatal(len(rows), err)
	}
}
