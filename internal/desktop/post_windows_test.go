package desktop

import (
	"context"
	"encoding/xml"
	"runtime"
	"testing"
	"testing/synctest"
	"time"
)

func TestCheckSetting(t *testing.T) {
	for _, tc := range []struct {
		hr      uint32
		setting int32
		want    error
	}{
		{0, 0, nil},
		{0x80070490, 0, nil}, // first use
		{0x80070005, 0, errUnavailable},
		{0x80004005, 0, errUnavailable},
		{0, 1, errDisabled},
		{0, 2, errDisabled},
		{0, 3, errDisabled},
		{0, 4, errDisabled},
	} {
		if got := checkSetting(tc.hr, tc.setting); got != tc.want {
			t.Errorf("checkSetting(%#x, %d) = %v, want %v", tc.hr, tc.setting, got, tc.want)
		}
	}
}

func TestWaitForToast(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		if err := waitForToast(t.Context()); err != nil || time.Since(start) != 2*time.Second {
			t.Fatalf("wait took %v: %v", time.Since(start), err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
		defer cancel()
		if err := waitForToast(ctx); err != context.DeadlineExceeded {
			t.Fatalf("expected deadline, got %v", err)
		}
	})
}

func TestToastXML(t *testing.T) {
	var result struct {
		Lines []string `xml:"visual>binding>text"`
	}
	title, body := "投递 & 测试", "<text>失败</text>"
	if err := xml.Unmarshal([]byte(toastXML(title, body)), &result); err != nil || len(result.Lines) != 2 || result.Lines[0] != title || result.Lines[1] != body {
		t.Fatal(result, err)
	}
}

func TestToastFactories(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := roInit.Call(1)
	if int32(hr) < 0 {
		t.Fatalf("RoInitialize: %x", hr)
	}
	defer roDone.Call()
	manager := factory("ToastNotificationManager", managerIID)
	if manager == nil {
		t.Fatal("missing manager")
	}
	defer manager.release()
	toast, err := newToast(manager, "本机测试", "投递失败 & <Test>")
	if err != nil {
		t.Fatal(err)
	}
	toast.release()
}
