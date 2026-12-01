//go:build linux && cgo

package clipboard

func tryNativeLinuxX11() (Provider, error) {
	return newDesignProvider("linux-x11")
}
