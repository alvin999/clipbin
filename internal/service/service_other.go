//go:build !windows && !darwin && !linux

package service

func Install(string) (Info, error) { return Info{}, ErrUnsupported }
func Uninstall() (Info, error)     { return Info{}, ErrUnsupported }
func Status() (Info, error)        { return Info{}, ErrUnsupported }
