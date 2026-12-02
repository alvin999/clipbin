//go:build windows

package instance

import (
	"os"
	"syscall"
)

const (
	swRestore = 9
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	user32                   = syscall.NewLazyDLL("user32.dll")
	procGetConsoleWindow     = kernel32.NewProc("GetConsoleWindow")
	procGetCurrentThreadId   = kernel32.NewProc("GetCurrentThreadId")
	procGetForegroundWindow  = user32.NewProc("GetForegroundWindow")
	procIsWindow             = user32.NewProc("IsWindow")
	procIsWindowVisible      = user32.NewProc("IsWindowVisible")
	procIsIconic             = user32.NewProc("IsIconic")
	procShowWindow           = user32.NewProc("ShowWindow")
	procSetForegroundWindow  = user32.NewProc("SetForegroundWindow")
	procBringWindowToTop     = user32.NewProc("BringWindowToTop")
	procAllowSetForeground   = user32.NewProc("AllowSetForegroundWindow")
	procGetWindowThreadPID   = user32.NewProc("GetWindowThreadProcessId")
	procAttachThreadInput    = user32.NewProc("AttachThreadInput")
)

func captureWindowPlatform() WindowInfo {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 || !isVisibleWindow(hwnd) {
		consoleHWND, _, _ := procGetConsoleWindow.Call()
		if consoleHWND != 0 && isVisibleWindow(consoleHWND) {
			hwnd = consoleHWND
		}
	}
	return WindowInfo{
		HWND: uint64(hwnd),
		PID:  os.Getpid(),
	}
}

func focusWindowPlatform(pid int, win WindowInfo) error {
	hwnd := uintptr(win.HWND)
	if hwnd == 0 || !isValidWindow(hwnd) {
		hwnd, _, _ = procGetConsoleWindow.Call()
	}
	if hwnd == 0 || !isValidWindow(hwnd) {
		return nil
	}

	if pid > 0 {
		_, _, _ = procAllowSetForeground.Call(uintptr(pid))
	}

	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		_, _, _ = procShowWindow.Call(hwnd, swRestore)
	}

	if ok, _, _ := procSetForegroundWindow.Call(hwnd); ok != 0 {
		_, _, _ = procBringWindowToTop.Call(hwnd)
		return nil
	}

	// Fallback: attach to the current foreground window's thread input to bypass focus lock.
	fgHWND, _, _ := procGetForegroundWindow.Call()
	if fgHWND != 0 && fgHWND != hwnd {
		fgTID, _, _ := procGetWindowThreadPID.Call(fgHWND, 0)
		curTID, _, _ := procGetCurrentThreadId.Call()
		if fgTID != 0 && curTID != 0 && fgTID != curTID {
			attached, _, _ := procAttachThreadInput.Call(curTID, fgTID, 1)
			_, _, _ = procBringWindowToTop.Call(hwnd)
			_, _, _ = procSetForegroundWindow.Call(hwnd)
			if attached != 0 {
				_, _, _ = procAttachThreadInput.Call(curTID, fgTID, 0)
			}
		}
	}
	return nil
}

func isValidWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	ok, _, _ := procIsWindow.Call(hwnd)
	return ok != 0
}

func isVisibleWindow(hwnd uintptr) bool {
	if !isValidWindow(hwnd) {
		return false
	}
	ok, _, _ := procIsWindowVisible.Call(hwnd)
	return ok != 0
}
