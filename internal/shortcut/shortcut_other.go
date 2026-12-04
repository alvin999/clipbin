//go:build !windows

package shortcut

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// SupportsAutoInstall reports whether this OS supports creating native global shortcuts automatically.
func SupportsAutoInstall() bool {
	return false
}

// HasWindowsTerminal reports whether Windows Terminal (wt.exe) is available.
func HasWindowsTerminal() bool {
	return false
}

// Create returns platform-specific instructions to bind a global shortcut without background daemons.
func Create(req Request) (Result, error) {
	validReq, err := ValidateRequest(req)
	if err != nil {
		return Result{}, err
	}

	exePath, err := os.Executable()
	if err != nil {
		exePath = "clipbin"
	} else if abs, absErr := filepath.Abs(exePath); absErr == nil {
		exePath = abs
	}

	cmdStr := exePath
	if validReq.Action == ActionApply {
		cmdStr = fmt.Sprintf("%s apply %s", exePath, validReq.TransformerID)
	}

	var hint string
	switch runtime.GOOS {
	case "darwin":
		hint = fmt.Sprintf("macOS 請於「捷徑」App 建立執行 Shell 指令：%s，再於系統設定指派快速鍵。", cmdStr)
	default:
		hint = fmt.Sprintf("Linux 桌面環境請於系統快速鍵設定新增自訂指令：%s（建議綁定 Ctrl+Alt+%s）。", cmdStr, validReq.Key)
	}

	return Result{
		Message:     hint,
		Hotkey:      "Ctrl+Alt+" + validReq.Key,
		CommandHint: cmdStr,
	}, nil
}

// RemoveAll is a no-op on non-Windows platforms.
func RemoveAll() (Result, error) {
	return Result{Message: "目前平台請直接於系統鍵盤設定中移除自訂快速鍵"}, nil
}

// List returns nil on non-Windows platforms.
func List() ([]string, error) {
	return nil, nil
}
