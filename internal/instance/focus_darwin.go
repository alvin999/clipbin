//go:build darwin

package instance

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

func captureWindowPlatform() WindowInfo {
	return WindowInfo{
		TermProgram: os.Getenv("TERM_PROGRAM"),
		PID:         os.Getpid(),
	}
}

func focusWindowPlatform(_ int, win WindowInfo) error {
	appName := resolveMacTerminalApp(win.TermProgram)
	if appName == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	script := fmt.Sprintf(`tell application %q to activate`, appName)
	return exec.CommandContext(ctx, "osascript", "-e", script).Run()
}

func resolveMacTerminalApp(termProgram string) string {
	switch strings.TrimSpace(termProgram) {
	case "Apple_Terminal":
		return "Terminal"
	case "iTerm.app":
		return "iTerm"
	case "WezTerm":
		return "WezTerm"
	case "Alacritty":
		return "Alacritty"
	case "kitty":
		return "kitty"
	case "ghostty":
		return "Ghostty"
	case "vscode":
		return "Visual Studio Code"
	case "":
		return "Terminal"
	default:
		return strings.TrimSuffix(termProgram, ".app")
	}
}
