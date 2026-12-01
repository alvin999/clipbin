//go:build !windows && !darwin && !linux

package clipboard

import "time"

// NewProvider provides a generic X11 CLI fallback on BSD and other Unix-like platforms.
func NewProvider() (Provider, error) {
	if hasBinary("xclip") {
		return newCommandProvider(CommandSpec{
			Name:         "unix-xclip",
			ReadTextCmd:  []string{"xclip", "-selection", "clipboard", "-o"},
			WriteTextCmd: []string{"xclip", "-selection", "clipboard"},
			PollInterval: 500 * time.Millisecond,
		}), nil
	}
	if hasBinary("xsel") {
		return newCommandProvider(CommandSpec{
			Name:         "unix-xsel",
			ReadTextCmd:  []string{"xsel", "--clipboard", "--output"},
			WriteTextCmd: []string{"xsel", "--clipboard", "--input"},
			PollInterval: 500 * time.Millisecond,
		}), nil
	}
	return nil, ErrUnavailable
}
