//go:build !windows

package tui

func isRunningInWindowsTerminal() bool {
	return false
}
