//go:build windows

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func isRunningInWindowsTerminal() bool {
	if os.Getenv("WT_SESSION") != "" || os.Getenv("WT_PROFILE_ID") != "" {
		return true
	}

	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snapshot)

	parentMap := make(map[uint32]uint32, 128)
	nameMap := make(map[uint32]string, 128)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snapshot, &entry); err != nil {
		return false
	}
	var hasWTProcess bool
	for {
		exe := strings.ToLower(filepath.Base(windows.UTF16ToString(entry.ExeFile[:])))
		parentMap[entry.ProcessID] = entry.ParentProcessID
		nameMap[entry.ProcessID] = exe
		if exe == "windowsterminal.exe" || exe == "openconsole.exe" {
			hasWTProcess = true
		}
		if err := windows.Process32Next(snapshot, &entry); err != nil {
			break
		}
	}

	pid := uint32(os.Getpid())
	for depth := 0; depth < 6; depth++ {
		ppid, ok := parentMap[pid]
		if !ok || ppid == 0 || ppid == pid {
			break
		}
		name := nameMap[ppid]
		if name == "windowsterminal.exe" || name == "openconsole.exe" {
			return true
		}
		pid = ppid
	}

	if hasWTProcess && isPseudoConsoleWindow() {
		return true
	}
	return false
}

func isPseudoConsoleWindow() bool {
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	user32 := windows.NewLazySystemDLL("user32.dll")

	getConsoleWindow := kernel32.NewProc("GetConsoleWindow")
	getClassNameW := user32.NewProc("GetClassNameW")
	isWindowVisible := user32.NewProc("IsWindowVisible")

	hwnd, _, _ := getConsoleWindow.Call()
	if hwnd == 0 {
		return true
	}

	var classBuf [64]uint16
	n, _, _ := getClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&classBuf[0])), uintptr(len(classBuf)))
	if n > 0 {
		className := windows.UTF16ToString(classBuf[:n])
		if strings.EqualFold(className, "PseudoConsoleWindow") {
			return true
		}
	}

	visible, _, _ := isWindowVisible.Call(hwnd)
	return visible == 0
}
