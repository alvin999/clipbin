package tray

import "testing"

func TestLaunchTerminalCommand(t *testing.T) {
	name, args := LaunchTerminalCommand(`C:\Tools\cliptonum.exe`, true)
	if name != "wt.exe" || len(args) != 2 || args[0] != "new-tab" || args[1] != `C:\Tools\cliptonum.exe` {
		t.Fatalf("unexpected Windows Terminal command: %s %v", name, args)
	}

	name, args = LaunchTerminalCommand(`C:\Tools\cliptonum.exe`, false)
	if name != "cmd.exe" || len(args) != 4 || args[0] != "/c" || args[3] != `C:\Tools\cliptonum.exe` {
		t.Fatalf("unexpected cmd.exe command: %s %v", name, args)
	}
}
