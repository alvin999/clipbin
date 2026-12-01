package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderTemplates(t *testing.T) {
	vbs := RenderWindowsVBS(`C:\Tools\cliptonum.exe`)
	if !strings.Contains(vbs, `""C:\Tools\cliptonum.exe"" daemon`) {
		t.Fatalf("unexpected Windows VBS template: %s", vbs)
	}

	plist := RenderDarwinPlist("/usr/local/bin/cliptonum")
	if !strings.Contains(plist, "<string>/usr/local/bin/cliptonum</string>") || !strings.Contains(plist, "<string>daemon</string>") {
		t.Fatalf("unexpected macOS plist template: %s", plist)
	}

	unit := RenderLinuxSystemd("/usr/local/bin/cliptonum")
	if !strings.Contains(unit, `ExecStart="/usr/local/bin/cliptonum" daemon`) {
		t.Fatalf("unexpected Linux systemd template: %s", unit)
	}
}

func TestInstallFileCreatesParentDirs(t *testing.T) {
	target := filepath.Join(t.TempDir(), "nested", "dir", "cliptonum.vbs")
	if err := installFile(target, []byte("test")); err != nil {
		t.Fatalf("installFile failed: %v", err)
	}
	if !fileExists(target) {
		t.Fatal("expected target file to exist")
	}
	_ = os.Remove(target)
}
