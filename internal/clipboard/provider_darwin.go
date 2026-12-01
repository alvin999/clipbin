//go:build darwin

package clipboard

import "time"

// NewProvider returns the Cocoa clipboard provider when CGO is enabled,
// falling back to pbcopy/pbpaste for pure-Go cross-compiled builds.
func NewProvider() (Provider, error) {
	if p, err := tryNativeDarwin(); err == nil {
		return p, nil
	}
	if hasBinary("pbcopy") && hasBinary("pbpaste") {
		return newCommandProvider(CommandSpec{
			Name:         "macos-pbcopy",
			ReadTextCmd:  []string{"pbpaste"},
			WriteTextCmd: []string{"pbcopy"},
			PollInterval: 500 * time.Millisecond,
		}), nil
	}
	return nil, ErrUnavailable
}
