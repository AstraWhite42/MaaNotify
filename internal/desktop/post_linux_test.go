package desktop

import (
	"os"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestDesktopImage(t *testing.T) {
	icon, err := os.ReadFile("../../web/mark.png")
	if err != nil {
		t.Fatal(err)
	}
	data, err := Icon(icon).imageData()
	if err != nil || dbus.SignatureOf(data).String() != "(iiibiiay)" || !data.Alpha || data.Width*4 != data.Stride || int(data.Stride*data.Height) != len(data.Pixels) {
		t.Fatal("invalid desktop image", err)
	}
}
