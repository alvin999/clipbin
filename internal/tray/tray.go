package tray

import (
	"context"
	"errors"
)

// ErrUnsupported indicates that the native system tray is not supported on this platform.
var ErrUnsupported = errors.New("system tray is currently only supported on Windows in pure-Go builds")

// Callbacks defines user actions triggered from the system tray icon or menu.
type Callbacks struct {
	OnOpenTUI  func()
	OnClean    func()
	OnExit     func()
}

// Options configures the system tray runner.
type Options struct {
	Tooltip   string
	Callbacks Callbacks
}

// LaunchTerminalCommand builds the OS command arguments to open an interactive TUI window.
func LaunchTerminalCommand(exePath string, hasWindowsTerminal bool) (name string, args []string) {
	if hasWindowsTerminal {
		return "wt.exe", []string{"new-tab", exePath}
	}
	return "cmd.exe", []string{"/c", "start", "", exePath}
}

// Run starts the native system tray event loop and blocks until ctx is canceled or the user exits.
func Run(ctx context.Context, opts Options) error {
	return runPlatform(ctx, opts)
}
