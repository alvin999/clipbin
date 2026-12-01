//go:build linux

package clipboard

import (
	"os"
	"time"
)

// NewProvider detects the active Linux display server (Wayland, WSL, or X11)
// and returns the best available clipboard backend.
func NewProvider() (Provider, error) {
	// 1. Wayland (wl-clipboard)
	if os.Getenv("WAYLAND_DISPLAY") != "" && hasBinary("wl-copy") && hasBinary("wl-paste") {
		return newCommandProvider(CommandSpec{
			Name:          "linux-wayland",
			ReadTextCmd:   []string{"wl-paste", "--no-newline"},
			WriteTextCmd:  []string{"wl-copy"},
			ReadImageCmd:  []string{"wl-paste", "--type", "image/png"},
			WriteImageCmd: []string{"wl-copy", "--type", "image/png"},
			PollInterval:  500 * time.Millisecond,
		}), nil
	}

	// 2. X11 native (CGO)
	if os.Getenv("DISPLAY") != "" {
		if p, err := tryNativeLinuxX11(); err == nil {
			return p, nil
		}
		if hasBinary("xclip") {
			return newCommandProvider(CommandSpec{
				Name:          "linux-xclip",
				ReadTextCmd:   []string{"xclip", "-selection", "clipboard", "-o"},
				WriteTextCmd:  []string{"xclip", "-selection", "clipboard"},
				ReadImageCmd:  []string{"xclip", "-selection", "clipboard", "-t", "image/png", "-o"},
				WriteImageCmd: []string{"xclip", "-selection", "clipboard", "-t", "image/png"},
				PollInterval:  500 * time.Millisecond,
			}), nil
		}
		if hasBinary("xsel") {
			return newCommandProvider(CommandSpec{
				Name:         "linux-xsel",
				ReadTextCmd:  []string{"xsel", "--clipboard", "--output"},
				WriteTextCmd: []string{"xsel", "--clipboard", "--input"},
				PollInterval: 500 * time.Millisecond,
			}), nil
		}
	}

	// 3. WSL Windows interop fallback
	if (os.Getenv("WSL_DISTRO_NAME") != "" || os.Getenv("WSL_INTEROP") != "") &&
		hasBinary("clip.exe") && hasBinary("powershell.exe") {
		return newCommandProvider(CommandSpec{
			Name:         "linux-wsl",
			ReadTextCmd:  []string{"powershell.exe", "-NoProfile", "-Command", "Get-Clipboard"},
			WriteTextCmd: []string{"clip.exe"},
			TrimTrailing: true,
			PollInterval: 700 * time.Millisecond,
		}), nil
	}

	return nil, ErrUnavailable
}
