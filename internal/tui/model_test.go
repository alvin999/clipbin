package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvin999/cliptonum/internal/clipboard"
	"github.com/alvin999/cliptonum/internal/storage"
	"github.com/alvin999/cliptonum/internal/transform"
	tea "github.com/charmbracelet/bubbletea"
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
	if !strings.Contains(model.View(), "cliptonum TUI") {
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

	// Switch to history mode via Tab.
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	model := updated.(Model)
	if model.mode != modeHistory {
		t.Fatal("expected modeHistory after Tab")
	}
	if cmd == nil {
		t.Fatal("expected loadHistoryCmd on Tab")
	}
	updated, _ = model.Update(cmd())
	model = updated.(Model)
	if len(model.history) != 2 {
		t.Fatalf("expected 2 history items, got %d", len(model.history))
	}

	// Pin first item.
	updated, cmd = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	model = updated.(Model)
	if cmd != nil {
		updated, _ = model.Update(cmd())
		model = updated.(Model)
	}
	if !model.history[0].Pinned {
		t.Fatal("expected first history item to be pinned")
	}

	// Send selected history item to transformer mode via 't'.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	model = updated.(Model)
	if model.mode != modeTransform {
		t.Fatal("expected modeTransform after 't'")
	}
	if model.previewText != "222" && model.previewText != "111" {
		t.Fatalf("unexpected previewText after loading history: %q", model.previewText)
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
