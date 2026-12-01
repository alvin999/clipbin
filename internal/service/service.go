package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrUnsupported indicates that automatic service installation is not supported on this OS.
var ErrUnsupported = errors.New("service installation unsupported on this operating system")

// Info describes the installed state and location of the background daemon service.
type Info struct {
	Installed bool
	Path      string
	Platform  string
}

// RenderWindowsVBS returns the VBScript content that launches cliptonum daemon silently.
func RenderWindowsVBS(binaryPath string) string {
	escaped := strings.ReplaceAll(binaryPath, `"`, `""`)
	return fmt.Sprintf("Set WshShell = CreateObject(\"WScript.Shell\")\r\nWshShell.Run \"\"\"%s\"\" daemon\", 0, False\r\n", escaped)
}

// RenderDarwinPlist returns the launchd plist XML for macOS user agents.
func RenderDarwinPlist(binaryPath string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.alvin999.cliptonum</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>daemon</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
</dict>
</plist>
`, binaryPath)
}

// RenderLinuxSystemd returns a systemd --user unit file for Linux.
func RenderLinuxSystemd(binaryPath string) string {
	return fmt.Sprintf(`[Unit]
Description=cliptonum clipboard history daemon
After=graphical-session.target

[Service]
ExecStart=%q daemon
Restart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
`, binaryPath)
}

func installFile(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o644)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
