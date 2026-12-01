package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderTemplates(t *testing.T) {
	vbs := RenderWindowsVBS(`C:\Tools\clipbin.exe`)
	if !strings.Contains(vbs, `""C:\Tools\clipbin.exe"" tray`) {
		t.Fatalf("unexpected Windows VBS template: %s", vbs)
	}

	plist := RenderDarwinPlist("/usr/local/bin/clipbin")
	if !strings.Contains(plist, "<string>/usr/local/bin/clipbin</string>") || !strings.Contains(plist, "<string>daemon</string>") {
		t.Fatalf("unexpected macOS plist template: %s", plist)
	}

	unit := RenderLinuxSystemd("/usr/local/bin/clipbin")
	if !strings.Contains(unit, `ExecStart="/usr/local/bin/clipbin" daemon`) {
		t.Fatalf("unexpected Linux systemd template: %s", unit)
	}
}

func TestInstallFileCreatesParentDirs(t *testing.T) {
	target := filepath.Join(t.TempDir(), "nested", "dir", "clipbin.vbs")
	if err := installFile(target, []byte("test")); err != nil {
		t.Fatalf("installFile failed: %v", err)
	}
	if !fileExists(target) {
		t.Fatal("expected target file to exist")
	}
	_ = os.Remove(target)
}
