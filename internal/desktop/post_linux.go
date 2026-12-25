package desktop

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"image/png"

	"github.com/godbus/dbus/v5"
)

// freedesktop.org image-data is a (iiibiiay) tuple with unpremultiplied RGBA.
type imageData struct {
	Width, Height, Stride int32
	Alpha                 bool
	Bits, Channels        int32
	Pixels                []byte
}

func (icon Icon) imageData() (imageData, error) {
	src, err := png.Decode(bytes.NewReader(icon))
	if err != nil {
		return imageData{}, err
	}
	dst := image.NewNRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	return imageData{int32(dst.Rect.Dx()), int32(dst.Rect.Dy()), int32(dst.Stride), true, 8, 4, dst.Pix}, nil
}

func (icon Icon) post(ctx context.Context, _ bool, title, message string) error {
	const service = "org.freedesktop.Notifications"
	bus, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return errUnavailable
	}
	defer bus.Close()
	obj := bus.Object(service, "/org/freedesktop/Notifications")
	if title == "" {
		if obj.CallWithContext(ctx, service+".GetCapabilities", 0).Err != nil {
			return errUnavailable
		}
		return nil
	}
	hints := map[string]dbus.Variant{}
	if data, err := icon.imageData(); err == nil {
		hints["image-data"] = dbus.MakeVariant(data)
	}
	if obj.CallWithContext(ctx, service+".Notify", 0, "MaaNotify", uint32(0), "", title, message, []string{}, hints, int32(-1)).Err != nil {
		return errUnavailable
	}
	return nil
}
