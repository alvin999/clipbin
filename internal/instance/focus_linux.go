//go:build linux

package instance

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"
)

func captureWindowPlatform() WindowInfo {
	return WindowInfo{
		WindowID:    os.Getenv("WINDOWID"),
		TermProgram: os.Getenv("TERM"),
		PID:         os.Getpid(),
	}
}

func focusWindowPlatform(pid int, win WindowInfo) error {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "" && pid > 0 {
		if _, err := exec.LookPath("hyprctl"); err == nil {
			if err := exec.CommandContext(ctx, "hyprctl", "dispatch", "focuswindow", fmt.Sprintf("pid:%d", pid)).Run(); err == nil {
				return nil
			}
		}
	}

	if os.Getenv("SWAYSOCK") != "" && pid > 0 {
		if _, err := exec.LookPath("swaymsg"); err == nil {
			if err := exec.CommandContext(ctx, "swaymsg", fmt.Sprintf("[pid=%d] focus", pid)).Run(); err == nil {
				return nil
			}
		}
	}

	if win.WindowID != "" {
		if _, err := exec.LookPath("xdotool"); err == nil {
			if err := exec.CommandContext(ctx, "xdotool", "windowactivate", win.WindowID).Run(); err == nil {
				return nil
			}
		}
		if _, err := exec.LookPath("wmctrl"); err == nil {
			if err := exec.CommandContext(ctx, "wmctrl", "-ia", win.WindowID).Run(); err == nil {
				return nil
			}
		}
	}
	return nil
}
