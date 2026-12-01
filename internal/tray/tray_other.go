//go:build !windows

package tray

import "context"

func runPlatform(context.Context, Options) error {
	return ErrUnsupported
}
