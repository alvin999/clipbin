package app

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/alvin999/cliptonum/internal/clipboard"
)

func TestRunCleanSubcommand(t *testing.T) {
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()
	_ = p.WriteText(ctx, "TW-987,654-B")

	var out bytes.Buffer
	if err := Run(ctx, []string{"clean"}, p, &out); err != nil {
		t.Fatalf("Run clean failed: %v", err)
	}

	got, err := p.ReadText(ctx)
	if err != nil {
		t.Fatalf("ReadText failed: %v", err)
	}
	if got != "987654" {
		t.Fatalf("expected 987654, got %q", got)
	}
	if !strings.Contains(out.String(), "987654") {
		t.Fatalf("expected output to mention 987654, got %q", out.String())
	}
}

func TestRunHelpSubcommand(t *testing.T) {
	var out bytes.Buffer
	if err := Run(context.Background(), []string{"help"}, clipboard.NewMemoryProvider(), &out); err != nil {
		t.Fatalf("Run help failed: %v", err)
	}
	if !strings.Contains(out.String(), "TUI") {
		t.Fatalf("expected help output to mention TUI, got %q", out.String())
	}
}
