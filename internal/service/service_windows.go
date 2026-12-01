//go:build windows

package service

import (
	"fmt"
	"os"
	"path/filepath"
)

func startupScriptPath() (string, error) {
	appData, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve AppData: %w", err)
	}
	return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup", "cliptonum-daemon.vbs"), nil
}

// Install registers cliptonum daemon in the current user's Windows Startup folder.
func Install(binaryPath string) (Info, error) {
	p, err := startupScriptPath()
	if err != nil {
		return Info{}, err
	}
	if err := installFile(p, []byte(RenderWindowsVBS(binaryPath))); err != nil {
		return Info{}, err
	}
	return Info{Installed: true, Path: p, Platform: "windows-startup"}, nil
}

// Uninstall removes the startup script from the Windows Startup folder.
func Uninstall() (Info, error) {
	p, err := startupScriptPath()
	if err != nil {
		return Info{}, err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return Info{}, err
	}
	return Info{Installed: false, Path: p, Platform: "windows-startup"}, nil
}

// Status checks whether the Windows Startup script exists.
func Status() (Info, error) {
	p, err := startupScriptPath()
	if err != nil {
		return Info{}, err
	}
	return Info{Installed: fileExists(p), Path: p, Platform: "windows-startup"}, nil
}
