//go:build windows

package shortcut

import "testing"

func TestResolveShortcutTarget(t *testing.T) {
	exe := `C:\Tools\clipbin.exe`
	wt := `C:\Users\xd\AppData\Local\Microsoft\WindowsApps\wt.exe`

	t.Run("standard TUI", func(t *testing.T) {
		target, args, style, _, label := resolveShortcutTarget(Request{
			Action: ActionTUI,
			Key:    "V",
		}, exe, wt)
		if target != exe || args != "" || style != 1 || label != "開始功能表捷徑" {
			t.Fatalf("unexpected standard target: target=%q args=%q style=%d label=%q", target, args, style, label)
		}
	})

	t.Run("focus mode TUI", func(t *testing.T) {
		target, args, style, _, label := resolveShortcutTarget(Request{
			Action:    ActionTUI,
			Key:       "V",
			FocusMode: true,
		}, exe, wt)
		wantArgs := `--focus --window new --title "clipbin" "C:\Tools\clipbin.exe"`
		if target != wt || args != wantArgs || style != 1 || label != "Windows Terminal 專注模式" {
			t.Fatalf("unexpected focus target: target=%q args=%q style=%d label=%q", target, args, style, label)
		}
	})

	t.Run("silent apply", func(t *testing.T) {
		target, args, style, _, _ := resolveShortcutTarget(Request{
			Action:        ActionApply,
			TransformerID: "digits-only",
			Key:           "D",
		}, exe, wt)
		if target != exe || args != "apply digits-only" || style != 7 {
			t.Fatalf("unexpected apply target: target=%q args=%q style=%d", target, args, style)
		}
	})
}
