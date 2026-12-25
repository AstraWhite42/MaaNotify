package desktop

import (
	"bytes"
	"context"
	"encoding/xml"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Unpackaged apps need a persistent identity and icon independent of the
// portable executable's location. Never modify the user's notification policy.
func (icon Icon) register() error {
	dir, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	dir = filepath.Join(dir, "MaaNotify")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, "notification.png")
	if old, err := os.ReadFile(path); err != nil || !bytes.Equal(old, icon) {
		tmp, err := os.CreateTemp(dir, "icon-*")
		if err != nil {
			return err
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.Write(icon)
		closeErr := tmp.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if err = os.Rename(tmp.Name(), path); err != nil {
			return err
		}
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\AppUserModelId\`+appID, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if err = key.SetStringValue("DisplayName", "MaaNotify"); err != nil {
		return err
	}
	return key.SetStringValue("IconUri", path)
}

const managerIID = "{50AC103F-D235-4598-BBEF-98FE4D1A3AD4}"

var (
	combase      = windows.NewLazySystemDLL("combase.dll")
	roInit       = combase.NewProc("RoInitialize")
	roDone       = combase.NewProc("RoUninitialize")
	createString = combase.NewProc("WindowsCreateString")
	deleteString = combase.NewProc("WindowsDeleteString")
	getFactory   = combase.NewProc("RoGetActivationFactory")
)

// Windows Runtime interfaces inherit six IInspectable slots. Keep all objects
// on the same COM apartment until Show returns and release in reverse order.
type object struct{ vtable *[9]uintptr }

func (o *object) release() { syscall.SyscallN(o.vtable[2], uintptr(unsafe.Pointer(o))) }

//go:uintptrescapes
func (o *object) hresult(slot int, args ...uintptr) uint32 {
	params := append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	hr, _, _ := syscall.SyscallN(o.vtable[slot], params...)
	return uint32(hr)
}

//go:uintptrescapes
func (o *object) call(slot int, args ...uintptr) bool {
	return int32(o.hresult(slot, args...)) >= 0
}

func checkSetting(hr uint32, setting int32) error {
	// Windows 10 can lack a settings entry until the first Show for this ID.
	const elementNotFound = 0x80070490 // HRESULT_FROM_WIN32(ERROR_NOT_FOUND)
	switch {
	case hr == elementNotFound:
		return nil
	case int32(hr) < 0:
		return errUnavailable
	case setting != 0:
		return errDisabled
	default:
		return nil
	}
}

// Show queues the toast. Tearing down the last MTA immediately can leave
// only a history entry on Windows 10. Keep it alive for a bounded grace
// period, including in the short-lived send command, within run's deadline.
func waitForToast(ctx context.Context) error {
	select {
	case <-time.After(2 * time.Second):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type hstring uintptr

func newString(s string) hstring {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return 0
	}
	var value hstring
	hr, _, _ := createString.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&value)))
	if int32(hr) < 0 {
		return 0
	}
	return value
}
func (h hstring) free() { deleteString.Call(uintptr(h)) }

func factory(name, iid string) *object {
	class := newString("Windows.UI.Notifications." + name)
	if class == 0 {
		return nil
	}
	defer class.free()
	guid, err := windows.GUIDFromString(iid)
	if err != nil {
		return nil
	}
	var obj *object
	hr, _, _ := getFactory.Call(uintptr(class), uintptr(unsafe.Pointer(&guid)), uintptr(unsafe.Pointer(&obj)))
	if int32(hr) < 0 {
		return nil
	}
	return obj
}

func toastXML(title, message string) string {
	var buf bytes.Buffer
	buf.WriteString(`<toast><visual><binding template="ToastGeneric"><text>`)
	xml.EscapeText(&buf, []byte(title))
	buf.WriteString("</text><text>")
	xml.EscapeText(&buf, []byte(message))
	buf.WriteString("</text></binding></visual></toast>")
	return buf.String()
}

func (icon Icon) post(ctx context.Context, _ bool, title, message string) error {
	if icon.register() != nil {
		return errUnavailable
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := roInit.Call(1) // RO_INIT_MULTITHREADED
	if int32(hr) < 0 {
		return errUnavailable
	}
	defer roDone.Call()
	manager := factory("ToastNotificationManager", managerIID)
	if manager == nil {
		return errUnavailable
	}
	defer manager.release()
	id := newString(appID)
	if id == 0 {
		return errUnavailable
	}
	defer id.free()
	var notifier *object
	if !manager.call(7, uintptr(id), uintptr(unsafe.Pointer(&notifier))) {
		return errUnavailable
	} // CreateToastNotifierWithId
	defer notifier.release()
	var setting int32
	status := notifier.hresult(8, uintptr(unsafe.Pointer(&setting)))
	if err := checkSetting(status, setting); err != nil {
		return err
	}
	if title == "" {
		return nil
	}

	toast, err := newToast(manager, title, message)
	if err != nil {
		return err
	}
	defer toast.release()
	if ctx.Err() != nil || !notifier.call(6, uintptr(unsafe.Pointer(toast))) {
		return errUnavailable
	}
	return waitForToast(ctx)
}

func newToast(manager *object, title, message string) (*object, error) {
	var doc, loader *object
	if !manager.call(8, 5, uintptr(unsafe.Pointer(&doc))) {
		return nil, errUnavailable
	} // GetTemplateContent(ToastText02)
	defer doc.release()
	iid, err := windows.GUIDFromString("{6CD0E74E-EE65-4489-9EBF-CA43E87BA637}") // IXmlDocumentIO
	if err != nil || !doc.call(0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&loader))) {
		return nil, errUnavailable
	}
	defer loader.release()
	payload := newString(toastXML(title, message))
	if payload == 0 {
		return nil, errUnavailable
	}
	defer payload.free()
	if !loader.call(6, uintptr(payload)) {
		return nil, errUnavailable
	} // LoadXml
	builder := factory("ToastNotification", "{04124B20-82C6-4229-B109-FD9ED4662B53}")
	if builder == nil {
		return nil, errUnavailable
	}
	defer builder.release()
	var toast *object
	if !builder.call(6, uintptr(unsafe.Pointer(doc)), uintptr(unsafe.Pointer(&toast))) {
		return nil, errUnavailable
	}
	return toast, nil
}
