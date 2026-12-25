package desktop

/*
#cgo CFLAGS: -fobjc-arc -fblocks
#cgo LDFLAGS: -framework Foundation -framework UserNotifications
#include <stdlib.h>
int localNotification(int request, const char *title, const char *body);
*/
import "C"

import (
	"context"
	"errors"
	"unsafe"
)

func (Icon) post(_ context.Context, request bool, title, message string) error {
	t, b := C.CString(title), C.CString(message)
	defer C.free(unsafe.Pointer(t))
	defer C.free(unsafe.Pointer(b))
	var ask C.int
	if request {
		ask = 1
	}
	switch C.localNotification(ask, t, b) {
	case 0:
		return nil
	case 1:
		return errDisabled
	case 2:
		return errors.New("请打开完整的 MaaNotify.app 以使用本机提醒")
	case 3:
		return errors.New("尚未授权，请重新开启本机提醒")
	default:
		return errUnavailable
	}
}
