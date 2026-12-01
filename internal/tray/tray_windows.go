//go:build windows

package tray

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmDestroy     = 0x0002
	wmCommand     = 0x0111
	wmRButtonUp   = 0x0205
	wmLButtonUp   = 0x0202
	wmLButtonDbl  = 0x0203
	wmContextMenu = 0x007B
	wmApp         = 0x8000
	wmTrayCallback = wmApp + 1

	nimAdd    = 0x00000000
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString    = 0x00000000
	mfSeparator = 0x00000800
	tpmBottom   = 0x0020
	tpmRight    = 0x0008

	idiApplication = 32512

	menuOpenTUI = 1001
	menuClean   = 1002
	menuExit    = 1003
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW  = user32.NewProc("RegisterClassExW")
	procCreateWindowExW   = user32.NewProc("CreateWindowExW")
	procDefWindowProcW    = user32.NewProc("DefWindowProcW")
	procDestroyWindow     = user32.NewProc("DestroyWindow")
	procPostQuitMessage   = user32.NewProc("PostQuitMessage")
	procPostMessageW      = user32.NewProc("PostMessageW")
	procGetMessageW       = user32.NewProc("GetMessageW")
	procTranslateMessage  = user32.NewProc("TranslateMessage")
	procDispatchMessageW  = user32.NewProc("DispatchMessageW")
	procLoadIconW         = user32.NewProc("LoadIconW")
	procCreatePopupMenu   = user32.NewProc("CreatePopupMenu")
	procAppendMenuW       = user32.NewProc("AppendMenuW")
	procTrackPopupMenu    = user32.NewProc("TrackPopupMenu")
	procDestroyMenu       = user32.NewProc("DestroyMenu")
	procSetForegroundWnd  = user32.NewProc("SetForegroundWindow")
	procGetCursorPos      = user32.NewProc("GetCursorPos")
	procShellNotifyIconW  = shell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW  = kernel32.NewProc("GetModuleHandleW")
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	x, y int32
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         windows.GUID
	hBalloonIcon     uintptr
}

var (
	activeMu   sync.Mutex
	activeOpts Options
	activeHwnd uintptr
)

func runPlatform(ctx context.Context, opts Options) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if opts.Tooltip == "" {
		opts.Tooltip = "clipbin（可立秉）- 剪貼簿管理與轉換"
	}

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, err := windows.UTF16PtrFromString("ClipbinTrayWindow")
	if err != nil {
		return err
	}

	hIcon, _, _ := procLoadIconW.Call(0, idiApplication)
	wndProcCb := syscall.NewCallback(wndProc)

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   wndProcCb,
		hInstance:     hInst,
		hIcon:         hIcon,
		lpszClassName: className,
		hIconSm:       hIcon,
	}

	if atom, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		// Class may already be registered in the same process; continue if CreateWindowExW succeeds.
		_ = callErr
	}

	hwnd, _, callErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(className)),
		0,
		0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW failed: %w", callErr)
	}

	activeMu.Lock()
	activeOpts = opts
	activeHwnd = hwnd
	activeMu.Unlock()

	defer func() {
		activeMu.Lock()
		activeHwnd = 0
		activeMu.Unlock()
	}()

	nid := notifyIconDataW{
		cbSize:           uint32(unsafe.Sizeof(notifyIconDataW{})),
		hWnd:             hwnd,
		uID:              1,
		uFlags:           nifMessage | nifIcon | nifTip,
		uCallbackMessage: wmTrayCallback,
		hIcon:            hIcon,
	}
	copyUTF16(nid.szTip[:], opts.Tooltip)

	if ok, _, callErr := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid))); ok == 0 {
		_, _, _ = procDestroyWindow.Call(hwnd)
		return fmt.Errorf("Shell_NotifyIconW(NIM_ADD) failed: %w", callErr)
	}
	defer func() {
		_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	}()

	// Stop message loop when ctx is canceled.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			activeMu.Lock()
			h := activeHwnd
			activeMu.Unlock()
			if h != 0 {
				_, _, _ = procPostMessageW.Call(h, wmDestroy, 0, 0)
			}
		case <-done:
		}
	}()

	var m winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	return nil
}

func wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmTrayCallback:
		switch uint32(lParam) {
		case wmLButtonDbl, wmLButtonUp:
			invokeCallback(func(cb Callbacks) {
				if cb.OnOpenTUI != nil {
					cb.OnOpenTUI()
				}
			})
		case wmRButtonUp, wmContextMenu:
			showContextMenu(hwnd)
		}
		return 0

	case wmCommand:
		switch uint32(wParam) & 0xFFFF {
		case menuOpenTUI:
			invokeCallback(func(cb Callbacks) {
				if cb.OnOpenTUI != nil {
					cb.OnOpenTUI()
				}
			})
		case menuClean:
			invokeCallback(func(cb Callbacks) {
				if cb.OnClean != nil {
					cb.OnClean()
				}
			})
		case menuExit:
			invokeCallback(func(cb Callbacks) {
				if cb.OnExit != nil {
					cb.OnExit()
				}
			})
			_, _, _ = procDestroyWindow.Call(hwnd)
		}
		return 0

	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func showContextMenu(hwnd uintptr) {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer func() {
		_, _, _ = procDestroyMenu.Call(hMenu)
	}()

	appendMenuItem(hMenu, mfString, menuOpenTUI, "開啟 clipbin（可立秉）TUI")
	appendMenuItem(hMenu, mfString, menuClean, "立即淨化剪貼簿數字")
	appendMenuItem(hMenu, mfSeparator, 0, "")
	appendMenuItem(hMenu, mfString, menuExit, "結束常駐 (Exit)")

	var pt point
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWnd.Call(hwnd)
	_, _, _ = procTrackPopupMenu.Call(
		hMenu,
		tpmBottom|tpmRight,
		uintptr(pt.x),
		uintptr(pt.y),
		0,
		hwnd,
		0,
	)
}

func appendMenuItem(hMenu uintptr, flags, id uint32, label string) {
	if flags == mfSeparator {
		_, _, _ = procAppendMenuW.Call(hMenu, uintptr(flags), 0, 0)
		return
	}
	ptr, err := windows.UTF16PtrFromString(label)
	if err != nil {
		return
	}
	_, _, _ = procAppendMenuW.Call(hMenu, uintptr(flags), uintptr(id), uintptr(unsafe.Pointer(ptr)))
}

func invokeCallback(fn func(Callbacks)) {
	activeMu.Lock()
	cb := activeOpts.Callbacks
	activeMu.Unlock()
	go fn(cb)
}

func copyUTF16(dst []uint16, s string) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return
	}
	n := len(dst) - 1
	if len(u) < n {
		n = len(u)
	}
	copy(dst[:n], u[:n])
	dst[n] = 0
}
