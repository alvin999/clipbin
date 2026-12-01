//go:build windows

package clipboard

// NewProvider returns the native Win32 clipboard provider on Windows.
func NewProvider() (Provider, error) {
	return newDesignProvider("windows-win32")
}
