//go:build darwin

package service

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func plistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, "Library", "LaunchAgents", "com.alvin999.cliptonum.plist"), nil
}

// Install creates the LaunchAgent plist and loads it via launchctl.
func Install(binaryPath string) (Info, error) {
	p, err := plistPath()
	if err != nil {
		return Info{}, err
	}
	if err := installFile(p, []byte(RenderDarwinPlist(binaryPath))); err != nil {
		return Info{}, err
	}
	_ = exec.Command("launchctl", "unload", p).Run()
	if out, err := exec.Command("launchctl", "load", "-w", p).CombinedOutput(); err != nil {
		return Info{Installed: true, Path: p, Platform: "macos-launchd"}, fmt.Errorf("launchctl load: %w (%s)", err, string(out))
	}
	return Info{Installed: true, Path: p, Platform: "macos-launchd"}, nil
}

// Uninstall unloads and removes the LaunchAgent plist.
func Uninstall() (Info, error) {
	p, err := plistPath()
	if err != nil {
		return Info{}, err
	}
	_ = exec.Command("launchctl", "unload", "-w", p).Run()
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return Info{}, err
	}
	return Info{Installed: false, Path: p, Platform: "macos-launchd"}, nil
}

// Status checks whether the LaunchAgent plist is installed.
func Status() (Info, error) {
	p, err := plistPath()
	if err != nil {
		return Info{}, err
	}
	return Info{Installed: fileExists(p), Path: p, Platform: "macos-launchd"}, nil
}
