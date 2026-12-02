//go:build !windows && !darwin && !linux

package instance

func captureWindowPlatform() WindowInfo {
	return WindowInfo{}
}

func focusWindowPlatform(int, WindowInfo) error {
	return nil
}
