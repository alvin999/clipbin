//go:build darwin && cgo

package clipboard

func tryNativeDarwin() (Provider, error) {
	return newDesignProvider("macos-cocoa")
}
