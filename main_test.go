package main

import (
	"strings"
	"testing"
)

func TestSendOptions(t *testing.T) {
	for _, tc := range []struct {
		args     string
		auto     bool
		port     int
		instance string
		preview  bool
	}{
		{"", true, 0, "", false},
		{"--instance daily --dry-run", true, 0, "daily", true},
		{"--port 12701", false, 12701, "", false},
		{"--port=12702 --instance one", false, 12702, "one", false},
		{"-port 65535 -dry-run", false, 65535, "", true},
		{"--port 1", false, 1, "", false},
	} {
		opts, err := parseSend("app", strings.Fields(tc.args))
		if err != nil || opts.AutoPort != tc.auto || opts.Port != tc.port || opts.Instance != tc.instance || opts.DryRun != tc.preview || opts.Executable != "app" {
			t.Errorf("%q: %+v %v", tc.args, opts, err)
		}
	}
	for _, args := range []string{"--port 0", "--port -1", "--port 65536", "--port x", "--port", "unexpected"} {
		if _, err := parseSend("app", strings.Fields(args)); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
}
