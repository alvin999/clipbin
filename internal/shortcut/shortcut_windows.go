//go:build windows

package shortcut

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// SupportsAutoInstall reports whether this OS supports creating native global shortcuts automatically.
func SupportsAutoInstall() bool {
	return true
}

// DefaultDir returns the Start Menu folder used to store clipbin shortcuts.
func DefaultDir() (string, error) {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		appData = filepath.Join(home, "AppData", "Roaming")
	}
	return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "clipbin"), nil
}

// Create creates or updates a Windows Start Menu .lnk shortcut with a Ctrl+Alt+<Key> hotkey.
func Create(req Request) (Result, error) {
	validReq, err := ValidateRequest(req)
	if err != nil {
		return Result{}, err
	}

	exePath, err := os.Executable()
	if err != nil {
		return Result{}, fmt.Errorf("無法取得執行檔路徑: %w", err)
	}
	exePath, err = filepath.Abs(exePath)
	if err != nil {
		return Result{}, fmt.Errorf("無法解析執行檔路徑: %w", err)
	}

	dir, err := DefaultDir()
	if err != nil {
		return Result{}, fmt.Errorf("無法取得開始功能表路徑: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Result{}, fmt.Errorf("建立捷徑資料夾失敗: %w", err)
	}

	lnkPath := filepath.Join(dir, shortcutFileName(validReq))
	hotkey := "Ctrl+Alt+" + validReq.Key

	args := ""
	windowStyle := 1
	desc := "啟動 clipbin（可立秉）剪貼簿工具"
	if validReq.Action == ActionApply {
		args = "apply " + validReq.TransformerID
		windowStyle = 7 // Minimized to avoid stealing focus during silent transform.
		label := validReq.TransformerName
		if label == "" {
			label = validReq.TransformerID
		}
		desc = fmt.Sprintf("clipbin 快速轉換：%s", label)
	}

	script := buildCreateLnkScript(lnkPath, exePath, filepath.Dir(exePath), args, hotkey, desc, windowStyle)
	if err := runPowerShell(script); err != nil {
		return Result{}, fmt.Errorf("建立 Windows 捷徑失敗: %w", err)
	}

	return Result{
		Message:      fmt.Sprintf("已設定全域快速鍵 %s（開始功能表捷徑）", hotkey),
		Hotkey:       hotkey,
		ShortcutPath: lnkPath,
	}, nil
}

// RemoveAll deletes all clipbin shortcuts from the Start Menu folder.
func RemoveAll() (Result, error) {
	dir, err := DefaultDir()
	if err != nil {
		return Result{}, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return Result{Message: "目前沒有已設定的 clipbin 快速鍵捷徑"}, nil
		}
		return Result{}, err
	}

	removed := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".lnk") {
			if err := os.Remove(filepath.Join(dir, entry.Name())); err == nil {
				removed++
			}
		}
	}
	_ = os.Remove(dir) // Clean up folder if empty.

	if removed == 0 {
		return Result{Message: "目前沒有已設定的 clipbin 快速鍵捷徑"}, nil
	}
	return Result{Message: fmt.Sprintf("已移除 %d 個 clipbin 快速鍵捷徑", removed)}, nil
}

// List returns the filenames of existing clipbin shortcuts in the Start Menu folder.
func List() ([]string, error) {
	dir, err := DefaultDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".lnk") {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

func buildCreateLnkScript(lnkPath, targetPath, workDir, args, hotkey, desc string, windowStyle int) string {
	return fmt.Sprintf(
		"$ws = New-Object -ComObject WScript.Shell; "+
			"$s = $ws.CreateShortcut('%s'); "+
			"$s.TargetPath = '%s'; "+
			"$s.WorkingDirectory = '%s'; "+
			"$s.Arguments = '%s'; "+
			"$s.Hotkey = '%s'; "+
			"$s.Description = '%s'; "+
			"$s.WindowStyle = %d; "+
			"$s.Save()",
		escapePS(lnkPath),
		escapePS(targetPath),
		escapePS(workDir),
		escapePS(args),
		escapePS(hotkey),
		escapePS(desc),
		windowStyle,
	)
}

func escapePS(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func runPowerShell(script string) error {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}
