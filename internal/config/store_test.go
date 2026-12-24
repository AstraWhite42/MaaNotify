package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestSavedCredentials(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	const saved = `{"rule":"failure","revision":"r1","channels":[{"id":"phone","type":"bark","name":"设备","enabled":true,"values":{"server":"https://example.org"},"stored":["key"],"ref":"device-ref"}]}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(saved), 0600); err != nil {
		t.Fatal(err)
	}
	if err := keyring.Set("MaaNotify", "device-ref", `{"key":"test-only"}`); err != nil {
		t.Fatal(err)
	}
	s := New(dir)
	cfg, err := s.Load()
	if err != nil || cfg.Rule != "failure" || len(cfg.Channels) != 1 {
		t.Fatal("failed to load saved config", err)
	}
	c := cfg.Channels[0]
	full, err := Unlock(c)
	if err != nil || full.Values["key"] != "test-only" || c.Values["key"] != "" {
		t.Fatal("incorrect credential isolation", err)
	}
	c.Values["server"] = "https://other.example.org"
	if err := s.Update(Change{Revision: cfg.Revision, Action: "save", Channel: c}); err == nil {
		t.Fatal("reused credentials on another server")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil || string(raw) != saved {
		t.Fatal("failed update changed saved config", err)
	}
	c.Values["key"] = "replacement-key"
	if err := s.Update(Change{Revision: cfg.Revision, Action: "save", Channel: c}); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil || strings.Contains(string(raw), "replacement-key") {
		t.Fatal("could not verify saved config", err)
	}
	cfg, err = New(dir).Load()
	if err != nil || len(cfg.Channels) != 1 {
		t.Fatal("could not reload channel", err)
	}
	full, err = Unlock(cfg.Channels[0])
	if err != nil || full.Values["key"] != "replacement-key" {
		t.Fatal("new key not stored", err)
	}
}
