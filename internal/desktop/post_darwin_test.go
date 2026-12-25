package desktop

import "testing"

func TestUnbundled(t *testing.T) {
	if err := (Icon{}).Check(false); err == nil || err == errUnavailable {
		t.Fatal("expected .app guard", err)
	}
}
