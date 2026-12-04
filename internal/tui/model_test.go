package tui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvin999/clipbin/internal/clipboard"
	"github.com/alvin999/clipbin/internal/config"
	"github.com/alvin999/clipbin/internal/snippets"
	"github.com/alvin999/clipbin/internal/storage"
	"github.com/alvin999/clipbin/internal/transform"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestModelLoadsClipboardAndAppliesTransform(t *testing.T) {
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()
	if err := p.WriteText(ctx, "Order: TW-123,456"); err != nil {
		t.Fatalf("WriteText failed: %v", err)
	}

	m := NewModel(ctx, p, transform.NewDefaultRegistry())

	// Execute loadClipboardCmd synchronously to simulate initial clipboard load.
	loadMsg := m.loadClipboardCmd()()
	updated, _ := m.Update(loadMsg)
	model := updated.(Model)

	if !model.hasText || model.original != "Order: TW-123,456" {
		t.Fatalf("expected clipboard text to load, got %q (hasText=%v)", model.original, model.hasText)
	}
	if model.previewText != "123456" {
		t.Fatalf("expected previewText 123456, got %q", model.previewText)
	}

	// Press 'y' to write back without quitting.
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if cmd == nil {
		t.Fatal("expected write command on 'y' key")
	}
	writeMsg := cmd()
	updated, quitCmd := updated.Update(writeMsg)
	if quitCmd != nil {
		t.Fatal("expected 'y' not to quit TUI")
	}
	model = updated.(Model)

	got, err := p.ReadText(ctx)
	if err != nil {
		t.Fatalf("ReadText failed: %v", err)
	}
	if got != "123456" {
		t.Fatalf("expected clipboard updated to 123456, got %q", got)
	}
	if !strings.Contains(model.View(), "clipbin（可立秉）TUI") {
		t.Fatal("expected View to render header")
	}
}

func TestModelSearchAndNavigation(t *testing.T) {
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()
	_ = p.WriteText(ctx, `{"a":1}`)

	m := NewModel(ctx, p, transform.NewDefaultRegistry())
	updated, _ := m.Update(m.loadClipboardCmd()())
	model := updated.(Model)

	// Enter search mode with '/'.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	model = updated.(Model)
	if !model.searching {
		t.Fatal("expected searching=true after '/'")
	}

	for _, r := range "json" {
		updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		model = updated.(Model)
	}
	if len(model.transformers) != 2 {
		t.Fatalf("expected 2 filtered json transformers, got %d", len(model.transformers))
	}

	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if model.searching {
		t.Fatal("expected searching=false after Enter")
	}

	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	model = updated.(Model)
	if model.cursor != 1 {
		t.Fatalf("expected cursor=1 after 'j', got %d", model.cursor)
	}
}

func TestModelHistoryModePinAndSendToTransform(t *testing.T) {
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()
	st, err := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("storage.Open failed: %v", err)
	}
	defer st.Close()

	_, _ = st.AddText("alpha-111", 50)
	_, _ = st.AddText("beta-222", 50)

	m := NewModelWithStore(ctx, p, transform.NewDefaultRegistry(), st)
	if m.mode != modeHistory {
		t.Fatal("expected NewModelWithStore to default to modeHistory")
	}

	// Load history entries on init.
	updated, _ := m.Update(m.loadHistoryCmd()())
	model := updated.(Model)
	if len(model.history) != 2 {
		t.Fatalf("expected 2 history items, got %d", len(model.history))
	}

	// Pin first item.
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	model = updated.(Model)
	if cmd != nil {
		updated, _ = model.Update(cmd())
		model = updated.(Model)
	}
	if !model.history[0].Pinned {
		t.Fatal("expected first history item to be pinned")
	}

	// Press 't' to send selected history item directly to transformer mode.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	model = updated.(Model)
	if model.mode != modeTransform {
		t.Fatal("expected modeTransform after 't' from history")
	}
	if model.previewText != "222" && model.previewText != "111" {
		t.Fatalf("unexpected previewText after 't' from history: %q", model.previewText)
	}

	// Switch back to history mode via Tab (transform -> history).
	updated, cmd = model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = updated.(Model)
	if model.mode != modeHistory {
		t.Fatal("expected modeHistory after Tab from transform")
	}
	if cmd == nil {
		t.Fatal("expected loadHistoryCmd on Tab back to history")
	}

	// Tab from history goes to snippets, then Tab goes to transform.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = updated.(Model)
	if model.mode != modeSnippets {
		t.Fatal("expected modeSnippets after Tab from history")
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = updated.(Model)
	if model.mode != modeTransform {
		t.Fatal("expected modeTransform after Tab from snippets")
	}
}

func TestModelDefaultModeOverride(t *testing.T) {
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()
	st, err := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("storage.Open failed: %v", err)
	}
	defer st.Close()

	m := NewModelWithOptions(ctx, p, transform.NewDefaultRegistry(), st, Options{DefaultMode: "transform"})
	if m.mode != modeTransform {
		t.Fatalf("expected DefaultMode=transform to start in modeTransform, got %v", m.mode)
	}
}

func TestModelEnterStaysOpenByDefaultAndLiveWatchUpdates(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p := clipboard.NewMemoryProvider()
	_ = p.WriteText(ctx, "Order 100")

	m := NewModelWithOptions(ctx, p, transform.NewDefaultRegistry(), nil, Options{QuitOnEnter: false})
	updated, _ := m.Update(m.loadClipboardCmd()())
	model := updated.(Model)

	// Enter should write back WITHOUT quitting when QuitOnEnter is false.
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected write command on Enter")
	}
	updated, quitCmd := updated.Update(cmd())
	if quitCmd != nil {
		t.Fatal("expected Enter not to quit when QuitOnEnter=false")
	}
	model = updated.(Model)

	// Simulate live watch event from another application.
	started := model.startWatchCmd()().(watchStartedMsg)
	_ = p.WriteText(ctx, "New-999-Text")

	updated, _ = model.Update(waitWatchCmd(started.ch)())
	model = updated.(Model)
	if model.original != "New-999-Text" || model.previewText != "999" {
		t.Fatalf("expected live watch to update original and preview, got original=%q preview=%q", model.original, model.previewText)
	}
}

func TestShortcutModalNavigation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p := clipboard.NewMemoryProvider()
	m := NewModel(ctx, p, transform.NewDefaultRegistry())

	// Press 's' to open shortcut modal.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	model := updated.(Model)
	if !model.showShortcut || model.shortcutStep != 0 {
		t.Fatalf("expected shortcut modal open at step 0, got show=%v step=%d", model.showShortcut, model.shortcutStep)
	}

	// Move down once -> Windows Terminal focus mode, move down twice -> apply selected transformer, then press Enter -> step 1.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	if updated.(Model).shortcutOption != shortcutOptTUIFocus {
		t.Fatalf("expected option focus mode (%d), got %d", shortcutOptTUIFocus, updated.(Model).shortcutOption)
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyDown})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if model.shortcutStep != 1 || model.shortcutOption != shortcutOptApply {
		t.Fatalf("expected step 1 with option apply, got step=%d opt=%d", model.shortcutStep, model.shortcutOption)
	}

	// Clearing input and pressing Enter should report validation error without closing.
	model.shortcutInput.SetValue("")
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if model.shortcutErr == nil || !model.showShortcut {
		t.Fatalf("expected validation error on empty key, got err=%v show=%v", model.shortcutErr, model.showShortcut)
	}

	// Esc from step 1 returns to step 0; Esc from step 0 closes modal.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	model = updated.(Model)
	if !model.showShortcut || model.shortcutStep != 0 {
		t.Fatalf("expected Esc to return to step 0, got show=%v step=%d", model.showShortcut, model.shortcutStep)
	}

	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	model = updated.(Model)
	if model.showShortcut {
		t.Fatal("expected second Esc to close shortcut modal")
	}
}

func TestModelQuickPickAndHistoryFilter(t *testing.T) {
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()
	st, err := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("storage.Open failed: %v", err)
	}
	defer st.Close()

	_, _ = st.AddText("first-item", 50)
	second, _ := st.AddText("second-item", 50)
	_, _ = st.TogglePin(second.ID)

	m := NewModelWithStore(ctx, p, transform.NewDefaultRegistry(), st)
	updated, _ := m.Update(m.loadHistoryCmd()())
	model := updated.(Model)

	// Press '2' to quick-copy the 2nd item ("first-item").
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	if cmd == nil {
		t.Fatal("expected write command on quick pick '2'")
	}
	updated, _ = updated.Update(cmd())
	model = updated.(Model)

	got, _ := p.ReadText(ctx)
	if got != "first-item" {
		t.Fatalf("expected quick pick '2' to copy first-item, got %q", got)
	}

	// Press 'f' to cycle filter to pinned-only.
	updated, cmd = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	model = updated.(Model)
	if model.historyFilter != filterPinned {
		t.Fatalf("expected filterPinned after 'f', got %v", model.historyFilter)
	}
	if cmd == nil {
		t.Fatal("expected loadHistoryCmd after 'f'")
	}
	updated, _ = model.Update(cmd())
	model = updated.(Model)
	if len(model.history) != 1 || !model.history[0].Pinned {
		t.Fatalf("expected only 1 pinned item, got %d", len(model.history))
	}
}

func TestModelInlineEditAndChainTransform(t *testing.T) {
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()
	_ = p.WriteText(ctx, "Order: 12-34")

	m := NewModel(ctx, p, transform.NewDefaultRegistry())
	updated, _ := m.Update(m.loadClipboardCmd()())
	model := updated.(Model)

	// Space chains the digits-only preview ("1234") as the new original input.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeySpace})
	model = updated.(Model)
	if model.original != "1234" {
		t.Fatalf("expected chained original to be 1234, got %q", model.original)
	}

	// Press 'e' to enter inline editing, update text, and save with Ctrl+S.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	model = updated.(Model)
	if !model.editing {
		t.Fatal("expected editing=true after 'e'")
	}
	model.editArea.SetValue("edited-999")
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	model = updated.(Model)
	if model.editing {
		t.Fatal("expected editing=false after Ctrl+S")
	}
	if cmd == nil {
		t.Fatal("expected write command on Ctrl+S")
	}
	_, _ = model.Update(cmd())

	got, _ := p.ReadText(ctx)
	if got != "edited-999" {
		t.Fatalf("expected clipboard to contain edited-999, got %q", got)
	}
}

func TestModelAutoCachesImageAndSavesToFile(t *testing.T) {
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()

	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{G: 200, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("png.Encode failed: %v", err)
	}
	if err := p.WriteImage(ctx, pngBuf.Bytes()); err != nil {
		t.Fatalf("WriteImage failed: %v", err)
	}

	tmpDir := t.TempDir()
	st, err := storage.Open(filepath.Join(tmpDir, "history.db"))
	if err != nil {
		t.Fatalf("storage.Open failed: %v", err)
	}
	defer st.Close()

	m := NewModelWithOptions(ctx, p, transform.NewDefaultRegistry(), st, Options{
		ImageCacheDir: filepath.Join(tmpDir, "images"),
	})

	updated, cmd := m.Update(m.loadClipboardCmd()())
	model := updated.(Model)
	if cmd == nil {
		t.Fatal("expected loadHistoryCmd after image load")
	}
	updated, _ = model.Update(cmd())
	model = updated.(Model)
	if len(model.history) != 1 || model.history[0].Format != clipboard.FormatImage {
		t.Fatalf("expected 1 cached image entry, got %+v", model.history)
	}

	// Press 'w' to open save image prompt, set target path, and press Enter.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	model = updated.(Model)
	if !model.savingImage {
		t.Fatal("expected savingImage=true after 'w'")
	}
	outPath := filepath.Join(tmpDir, "exported.png")
	model.savePathInput.SetValue(outPath)
	updated, cmd = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("expected saveImageToFileCmd on Enter")
	}
	updated, _ = model.Update(cmd())
	model = updated.(Model)
	if model.statusIsErr {
		t.Fatalf("unexpected error saving image: %s", model.statusMsg)
	}
	if data, err := os.ReadFile(outPath); err != nil || len(data) == 0 {
		t.Fatalf("expected exported png file, err=%v len=%d", err, len(data))
	}
}

func TestModelPreviewScroll(t *testing.T) {
	p := clipboard.NewMemoryProvider()
	m := NewModel(context.Background(), p, transform.NewDefaultRegistry())

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	model := updated.(Model)
	if model.previewScroll != 5 {
		t.Fatalf("expected previewScroll=5 after PgDown, got %d", model.previewScroll)
	}

	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	model = updated.(Model)
	if model.previewScroll != 0 {
		t.Fatalf("expected previewScroll=0 after PgUp, got %d", model.previewScroll)
	}
}

func TestModelExternalFocusReloadsClipboard(t *testing.T) {
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()
	_ = p.WriteText(ctx, "initial")

	m := NewModel(ctx, p, transform.NewDefaultRegistry())
	updated, _ := m.Update(m.loadClipboardCmd()())
	model := updated.(Model)

	// Update clipboard externally, then simulate ExternalFocusMsg from a secondary shortcut launch.
	_ = p.WriteText(ctx, "updated-999")
	updated, cmd := model.Update(ExternalFocusMsg{})
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("expected ExternalFocusMsg to return loadClipboardCmd")
	}
	updated, _ = model.Update(cmd())
	model = updated.(Model)
	if model.original != "updated-999" {
		t.Fatalf("expected clipboard reloaded to updated-999, got %q", model.original)
	}
}

func TestModelSettingsModalSavesConfig(t *testing.T) {
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()
	cfgPath := filepath.Join(t.TempDir(), "clipbin", "config.toml")

	m := NewModelWithOptions(ctx, p, transform.NewDefaultRegistry(), nil, Options{
		Config:     config.Default(),
		ConfigPath: cfgPath,
	})

	// Open settings modal with 'c'
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	model := updated.(Model)
	if !model.showSettings {
		t.Fatal("expected showSettings=true after pressing c")
	}

	// Toggle default_mode from history -> transform
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRight})
	model = updated.(Model)
	if model.settingsDraft.DefaultMode != "transform" {
		t.Fatalf("expected DefaultMode=transform, got %q", model.settingsDraft.DefaultMode)
	}

	// Move down twice to quit_on_enter and toggle it to true
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(Model)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(Model)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeySpace})
	model = updated.(Model)
	if !model.settingsDraft.QuitOnEnter {
		t.Fatal("expected QuitOnEnter=true after toggling")
	}

	// Save with Ctrl+S
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	model = updated.(Model)
	if model.showSettings {
		t.Fatal("expected settings modal to close after Ctrl+S")
	}
	if !model.quitOnEnter {
		t.Fatal("expected model.quitOnEnter updated to true")
	}

	loaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	if loaded.DefaultMode != "transform" || !loaded.QuitOnEnter {
		t.Fatalf("unexpected saved config: %+v", loaded)
	}
}

func TestViewDoesNotOverflowHeightWithCJKHistory(t *testing.T) {
	p := clipboard.NewMemoryProvider()
	m := NewModel(context.Background(), p, transform.NewDefaultRegistry())
	m.mode = modeHistory

	longCJK := "生產方式、出生週數、懷孕週數、當日檢查及時間、洗腎時間、大林床頭卡 API 已完成"
	m.history = make([]storage.Entry, 25)
	for i := range m.history {
		m.history[i] = storage.Entry{
			ID:      string(rune('a' + i)),
			Format:  clipboard.FormatText,
			Content: longCJK + "\n" + longCJK,
		}
	}

	for _, h := range []int{16, 20, 24, 28, 32, 40} {
		updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: h})
		model := updated.(Model)
		view := model.View()
		lines := strings.Split(view, "\n")
		if len(lines) > h {
			t.Fatalf("height=%d: View() produced %d lines, exceeding terminal height", h, len(lines))
		}
		if !strings.Contains(lines[0], "clipbin") {
			t.Fatalf("height=%d: expected header on first line, got %q", h, lines[0])
		}
		for idx, line := range lines {
			if w := lipgloss.Width(line); w > 100 {
				t.Fatalf("height=%d line %d width=%d exceeds terminal width 100", h, idx, w)
			}
		}
	}
}

func TestHelpModalScrollAndClose(t *testing.T) {
	p := clipboard.NewMemoryProvider()
	m := NewModel(context.Background(), p, transform.NewDefaultRegistry())

	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 16})
	model := updated.(Model)

	// Open help modal with '?'
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	model = updated.(Model)
	if !model.showHelp {
		t.Fatal("expected showHelp to be true after pressing '?'")
	}
	if model.helpScroll != 0 {
		t.Fatalf("expected initial helpScroll=0, got %d", model.helpScroll)
	}

	viewTop := model.View()
	if lines := strings.Split(viewTop, "\n"); len(lines) > 16 {
		t.Fatalf("help View() produced %d lines, exceeding terminal height 16", len(lines))
	}
	if !strings.Contains(viewTop, "循環切換「剪貼簿 → 常用片段 → 編輯／轉換」") {
		t.Fatalf("expected first help item visible at top, got:\n%s", viewTop)
	}
	if strings.Contains(viewTop, "q / Esc     退出") {
		t.Fatalf("expected last help item not visible at top in 16-row terminal, got:\n%s", viewTop)
	}

	// Scroll down with down / j; background cursor must remain unchanged.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(Model)
	if model.helpScroll != 1 {
		t.Fatalf("expected helpScroll=1 after KeyDown, got %d", model.helpScroll)
	}
	if model.cursor != 0 {
		t.Fatalf("expected background cursor to stay 0 while help is open, got %d", model.cursor)
	}

	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	model = updated.(Model)
	if model.helpScroll != 2 {
		t.Fatalf("expected helpScroll=2 after 'j', got %d", model.helpScroll)
	}

	// Scroll up with up / k.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyUp})
	model = updated.(Model)
	if model.helpScroll != 1 {
		t.Fatalf("expected helpScroll=1 after KeyUp, got %d", model.helpScroll)
	}

	// Jump to bottom with End -> last item should now be visible.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnd})
	model = updated.(Model)
	if model.helpScroll == 0 {
		t.Fatal("expected helpScroll > 0 after KeyEnd")
	}
	viewBottom := model.View()
	if !strings.Contains(viewBottom, "q / Esc     退出") {
		t.Fatalf("expected last help item visible at bottom, got:\n%s", viewBottom)
	}

	// PageUp moves up, Home returns to top.
	prevScroll := model.helpScroll
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	model = updated.(Model)
	if model.helpScroll >= prevScroll {
		t.Fatalf("expected helpScroll < %d after KeyPgUp, got %d", prevScroll, model.helpScroll)
	}

	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyHome})
	model = updated.(Model)
	if model.helpScroll != 0 {
		t.Fatalf("expected helpScroll=0 after KeyHome, got %d", model.helpScroll)
	}

	// Esc closes help modal.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	model = updated.(Model)
	if model.showHelp {
		t.Fatal("expected showHelp=false after KeyEsc")
	}
}

func TestSnippetsModeQuickCopyGroupSwitchAndModal(t *testing.T) {
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()
	snipPath := filepath.Join(t.TempDir(), "snippets.toml")
	st := snippets.Default()

	m := NewModelWithOptions(ctx, p, transform.NewDefaultRegistry(), nil, Options{
		DefaultMode:  "snippets",
		Snippets:     &st,
		SnippetsPath: snipPath,
	})
	if m.mode != modeSnippets {
		t.Fatalf("expected modeSnippets, got %v", m.mode)
	}

	// Switch to next group ("公司資訊") and quick copy slot 1 ("公司統編" = 12345678).
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRight})
	model := updated.(Model)
	if model.snippetGroupIdx != 1 {
		t.Fatalf("expected snippetGroupIdx=1, got %d", model.snippetGroupIdx)
	}

	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("expected writeClipboardCmd when pressing '1' in snippets mode")
	}
	msg := cmd()
	updated, _ = model.Update(msg)
	model = updated.(Model)

	got, err := p.ReadText(ctx)
	if err != nil || got != "12345678" {
		t.Fatalf("expected clipboard text '12345678', got %q (err=%v)", got, err)
	}

	// Swap slot 2 ("公司地址") up to slot 1 with '[' and verify persistence.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(Model)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
	model = updated.(Model)
	if model.snippetCursor != 0 {
		t.Fatalf("expected snippetCursor=0 after '[', got %d", model.snippetCursor)
	}

	reloaded, err := snippets.Load(snipPath)
	if err != nil {
		t.Fatalf("snippets.Load failed: %v", err)
	}
	if reloaded.Groups[1].Items[0].Shortcut != "addr" {
		t.Fatalf("expected 'addr' moved to slot 0, got %q", reloaded.Groups[1].Items[0].Shortcut)
	}

	// Verify rendered view shows group tabs and fits terminal height cleanly.
	model.width = 100
	model.height = 28
	view := model.View()
	if !strings.Contains(view, "個人常用") || !strings.Contains(view, "公司資訊") || !strings.Contains(view, "匯款資訊") {
		t.Fatalf("expected group tabs visible in snippets View(), got:\n%s", view)
	}
	if lines := strings.Split(view, "\n"); len(lines) > 28 {
		t.Fatalf("snippets View() produced %d lines, exceeding terminal height 28", len(lines))
	}
}

func TestQuickSnipShortcutFromAnyTabRequiresExactMatch(t *testing.T) {
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()
	st, err := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("storage.Open failed: %v", err)
	}
	defer st.Close()

	snip := snippets.Default()
	m := NewModelWithOptions(ctx, p, transform.NewDefaultRegistry(), st, Options{
		Snippets: &snip,
	})
	if m.mode != modeHistory {
		t.Fatalf("expected modeHistory, got %v", m.mode)
	}

	// Open quick snip prompt with ':' and enter partial prefix "ub" -> must NOT match.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	model := updated.(Model)
	if !model.quickSnipActive {
		t.Fatal("expected quickSnipActive=true after ':'")
	}
	for _, r := range "ub" {
		updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		model = updated.(Model)
	}
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if !model.statusIsErr || cmd != nil {
		t.Fatalf("expected partial prefix 'ub' to fail without copying, statusIsErr=%v cmd=%v", model.statusIsErr, cmd)
	}

	// Open ':' and enter exact shortcut "ubn" -> copies 12345678 while staying in modeHistory.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	model = updated.(Model)
	for _, r := range "ubn" {
		updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		model = updated.(Model)
	}
	updated, cmd = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("expected writeClipboardCmd for exact shortcut 'ubn'")
	}
	msg := cmd()
	updated, _ = model.Update(msg)
	model = updated.(Model)

	got, err := p.ReadText(ctx)
	if err != nil || got != "12345678" {
		t.Fatalf("expected clipboard '12345678', got %q (err=%v)", got, err)
	}
	if model.mode != modeHistory {
		t.Fatalf("expected mode to stay modeHistory, got %v", model.mode)
	}
}
