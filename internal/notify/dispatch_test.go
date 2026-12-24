package notify

import (
	"testing"

	"MaaNotify/internal/mxu"
)

func TestRules(t *testing.T) {
	for _, tc := range []struct {
		report           mxu.Report
		success, failure bool
	}{
		{mxu.Report{}, true, true},
		{mxu.Report{Success: 1}, true, false},
		{mxu.Report{Success: 1, Failed: []string{"error"}}, false, true},
		{mxu.Report{Success: 1, Skipped: 1}, false, false},
		{mxu.Report{Cancelled: 1}, false, false},
	} {
		if !matches(tc.report, "always") || matches(tc.report, "success") != tc.success || matches(tc.report, "failure") != tc.failure {
			t.Error(tc)
		}
	}
}
