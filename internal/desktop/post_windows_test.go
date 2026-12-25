package desktop

import (
	"encoding/xml"
	"runtime"
	"testing"
)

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
