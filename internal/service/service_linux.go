//go:build linux

package service

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func unitPath() (string, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve config dir: %w", err)
	}
	return filepath.Join(cfgDir, "systemd", "user", "cliptonum.service"), nil
}

// Install writes a systemd --user service unit and enables it.
func Install(binaryPath string) (Info, error) {
	p, err := unitPath()
	if err != nil {
		return Info{}, err
	}
	if err := installFile(p, []byte(RenderLinuxSystemd(binaryPath))); err != nil {
		return Info{}, err
	}
	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	if out, err := exec.Command("systemctl", "--user", "enable", "--now", "cliptonum.service").CombinedOutput(); err != nil {
		return Info{Installed: true, Path: p, Platform: "linux-systemd"}, fmt.Errorf("systemctl enable: %w (%s)", err, string(out))
	}
	return Info{Installed: true, Path: p, Platform: "linux-systemd"}, nil
}

// Uninstall disables and removes the systemd --user service unit.
func Uninstall() (Info, error) {
	p, err := unitPath()
	if err != nil {
		return Info{}, err
	}
	_ = exec.Command("systemctl", "--user", "disable", "--now", "cliptonum.service").Run()
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return Info{}, err
	}
	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	return Info{Installed: false, Path: p, Platform: "linux-systemd"}, nil
}

// Status checks whether the systemd --user service unit exists.
func Status() (Info, error) {
	p, err := unitPath()
	if err != nil {
		return Info{}, err
	}
	return Info{Installed: fileExists(p), Path: p, Platform: "linux-systemd"}, nil
}
