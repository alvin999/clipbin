package app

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

func TestRunSaveSubcommand(t *testing.T) {
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()

	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("png.Encode failed: %v", err)
	}
	if err := p.WriteImage(ctx, pngBuf.Bytes()); err != nil {
		t.Fatalf("WriteImage failed: %v", err)
	}

	tmpDir := t.TempDir()
	pngOut := filepath.Join(tmpDir, "out.png")
	var out bytes.Buffer
	if err := Run(ctx, []string{"save", pngOut}, p, &out); err != nil {
		t.Fatalf("Run save png failed: %v", err)
	}
	if data, err := os.ReadFile(pngOut); err != nil || len(data) == 0 {
		t.Fatalf("expected saved png file, err=%v len=%d", err, len(data))
	}

	jpgOut := filepath.Join(tmpDir, "out.jpg")
	out.Reset()
	if err := Run(ctx, []string{"save", jpgOut}, p, &out); err != nil {
		t.Fatalf("Run save jpg failed: %v", err)
	}
	if data, err := os.ReadFile(jpgOut); err != nil || len(data) < 2 || data[0] != 0xFF || data[1] != 0xD8 {
		t.Fatalf("expected valid JPEG header, err=%v len=%d", err, len(data))
	}
}

func TestRunSnipSubcommand(t *testing.T) {
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()

	var out bytes.Buffer
	if err := Run(ctx, []string{"snip", "list"}, p, &out); err != nil {
		t.Fatalf("Run snip list failed: %v", err)
	}
	if !strings.Contains(out.String(), "ubn") {
		t.Fatalf("expected default snippet 'ubn' in list output, got:\n%s", out.String())
	}

	out.Reset()
	if err := Run(ctx, []string{"snip", "ubn"}, p, &out); err != nil {
		t.Fatalf("Run snip ubn failed: %v", err)
	}
	got, err := p.ReadText(ctx)
	if err != nil || got != "12345678" {
		t.Fatalf("expected clipboard '12345678', got %q (err=%v)", got, err)
	}
}

func TestShouldFastFocus(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{nil, true},
		{[]string{}, true},
		{[]string{"tui"}, true},
		{[]string{"tui", "--mode", "snippets"}, true},
		{[]string{"--mode", "history"}, true},
		{[]string{"--mode"}, false},
		{[]string{"--new"}, false},
		{[]string{"tui", "--new"}, false},
		{[]string{"clean"}, false},
		{[]string{"apply", "digits-only"}, false},
		{[]string{"help"}, false},
	}

	for _, tc := range cases {
		if got := ShouldFastFocus(tc.args); got != tc.want {
			t.Fatalf("ShouldFastFocus(%v) = %v, want %v", tc.args, got, tc.want)
		}
	}
}
