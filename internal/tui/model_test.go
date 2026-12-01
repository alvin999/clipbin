package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/alvin999/cliptonum/internal/clipboard"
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

	// Execute Init command synchronously to simulate clipboard load.
	loadMsg := m.Init()()
	updated, _ := m.Update(loadMsg)
	model := updated.(Model)

	if !model.hasText || model.original != "Order: TW-123,456" {
		t.Fatalf("expected clipboard text to load, got %q (hasText=%v)", model.original, model.hasText)
	}
	// Default first transformer is digits-only.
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
	updated, _ := m.Update(m.Init()())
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

	// Confirm search with Enter, then navigate down.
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
