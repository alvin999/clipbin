package instance

// CaptureWindow records identifiers of the current terminal window for later foreground activation.
func CaptureWindow() WindowInfo {
	return captureWindowPlatform()
}

// FocusWindow attempts to bring the terminal window described by win to the foreground.
func FocusWindow(pid int, win WindowInfo) error {
	return focusWindowPlatform(pid, win)
}
