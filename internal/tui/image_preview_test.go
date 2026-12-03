package tui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/alvin999/clipbin/internal/clipboard"
	"github.com/alvin999/clipbin/internal/storage"
	"github.com/alvin999/clipbin/internal/transform"
	tea "github.com/charmbracelet/bubbletea"
)

func TestRenderImagePreviewHalfBlocksAndBounds(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 15))
	for y := 0; y < 15; y++ {
		for x := 0; x < 40; x++ {
			img.Set(x, y, color.RGBA{R: 255, G: 80, B: 40, A: 255})
		}
	}

	out := renderImagePreview(img, 20, 10, true)
	if out == "" {
		t.Fatal("expected non-empty rendered preview")
	}
	if !strings.Contains(out, "▀") {
		t.Fatalf("expected half-block character in output, got %q", out)
	}
	if !strings.Contains(out, "\x1b[38;2;") {
		t.Fatalf("expected truecolor ANSI sequence in output")
	}

	lines := strings.Split(out, "\n")
	if len(lines) > 10 {
		t.Fatalf("expected at most 10 rows, got %d", len(lines))
	}
	// 40x15 scaled to maxCols=20 -> 20x8 pixels -> 4 rows; odd height test below.
	if len(lines) != 4 {
		t.Fatalf("expected 4 rows for 20x8 scaled image, got %d", len(lines))
	}

	// Odd pixel height (5px -> 3 rows, last row uses default bg \x1b[49m)
	oddImg := image.NewRGBA(image.Rect(0, 0, 10, 5))
	for y := 0; y < 5; y++ {
		for x := 0; x < 10; x++ {
			oddImg.Set(x, y, color.RGBA{R: 10, G: 20, B: 30, A: 255})
		}
	}
	oddOut := renderImagePreview(oddImg, 20, 10, true)
	if !strings.Contains(oddOut, "\x1b[49m") {
		t.Fatalf("expected default background escape sequence on odd bottom row")
	}
	if gotRows := len(strings.Split(oddOut, "\n")); gotRows != 3 {
		t.Fatalf("expected 3 rows for 10x5 image, got %d", gotRows)
	}
}

func TestRenderImagePreviewTooSmallAndASCII(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	if out := renderImagePreview(img, 4, 5, true); out != "" {
		t.Fatalf("expected empty output when cols < min, got %q", out)
	}
	if out := renderImagePreview(img, 20, 2, true); out != "" {
		t.Fatalf("expected empty output when rows < min, got %q", out)
	}

	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			img.Set(x, y, color.RGBA{R: 240, G: 240, B: 240, A: 255})
		}
	}
	asciiOut := renderImagePreview(img, 10, 6, false)
	if asciiOut == "" {
		t.Fatal("expected non-empty ASCII fallback output")
	}
	if strings.Contains(asciiOut, "\x1b[") {
		t.Fatalf("expected no ANSI escape codes in ASCII mode, got %q", asciiOut)
	}
}

func TestRenderImagePreviewTransparentAlpha(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	// All pixels transparent (A=0) should blend with checkerboard (40,42,46) and (58,60,66), not pure black (0,0,0).
	out := renderImagePreview(img, 10, 6, true)
	if !strings.Contains(out, "38;2;40;42;46") && !strings.Contains(out, "38;2;58;60;66") {
		t.Fatalf("expected checkerboard blend colors for transparent pixels, got %q", out)
	}
}

func TestModelImagePreviewAsyncAndToggle(t *testing.T) {
	t.Setenv("CLIPBIN_IMAGE_PROTOCOL", "halfblock")
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()

	img := image.NewRGBA(image.Rect(0, 0, 16, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 50, G: 160, B: 220, A: 255})
		}
	}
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

	// Load clipboard image -> triggers loadHistoryCmd.
	updated, cmd := m.Update(m.loadClipboardCmd()())
	model := updated.(Model)
	if cmd == nil {
		t.Fatal("expected loadHistoryCmd")
	}

	// Execute loadHistoryCmd -> triggers syncImagePreviewCmd.
	updated, previewCmd := model.Update(cmd())
	model = updated.(Model)
	if previewCmd == nil {
		t.Fatal("expected syncImagePreviewCmd when selecting image history entry")
	}
	if !model.imagePreviewLoading {
		t.Fatal("expected imagePreviewLoading=true while async preview is pending")
	}

	// Execute async preview cmd and feed result back.
	updated, _ = model.Update(previewCmd())
	model = updated.(Model)
	if model.imagePreviewLoading {
		t.Fatal("expected imagePreviewLoading=false after imagePreviewLoadedMsg")
	}
	if model.imagePreviewErr != nil {
		t.Fatalf("unexpected imagePreviewErr: %v", model.imagePreviewErr)
	}
	if model.imagePreviewText == "" {
		t.Fatal("expected rendered imagePreviewText")
	}
	view := model.View()
	if !strings.Contains(view, "m 切換模式") {
		t.Fatalf("expected preview hint in view, got:\n%s", view)
	}

	// Press 'v' to toggle off visual preview.
	updated, cmd = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	model = updated.(Model)
	if model.imagePreviewEnabled {
		t.Fatal("expected imagePreviewEnabled=false after pressing 'v'")
	}
	if cmd != nil {
		t.Fatal("expected no async cmd when disabling visual preview")
	}
	if !strings.Contains(model.View(), "v 開啟視覺預覽") {
		t.Fatalf("expected metadata-only hint when preview disabled")
	}

	// Press 'v' again to re-enable: should hit cache synchronously without returning an async cmd.
	updated, cmd = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	model = updated.(Model)
	if !model.imagePreviewEnabled {
		t.Fatal("expected imagePreviewEnabled=true after second 'v'")
	}
	if cmd != nil {
		t.Fatal("expected cache hit with nil cmd when re-enabling preview")
	}
	if model.imagePreviewText == "" {
		t.Fatal("expected cached imagePreviewText to be restored")
	}
}

func TestDetectImageProtocol(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("KITTY_WINDOW_ID", "")
	t.Setenv("GHOSTTY_RESOURCES_DIR", "")
	t.Setenv("KONSOLE_VERSION", "")
	t.Setenv("WT_SESSION", "")
	t.Setenv("WT_PROFILE_ID", "")
	t.Setenv("TMUX", "")
	t.Setenv("STY", "")
	t.Setenv("CLIPBIN_IMAGE_PROTOCOL", "")

	t.Setenv("TMUX", "1")
	if got := detectImageProtocol(); got != protoHalfBlock {
		t.Fatalf("expected protoHalfBlock inside TMUX, got %v", got)
	}
	t.Setenv("TMUX", "")

	if runtime.GOOS == "windows" {
		t.Setenv("WT_SESSION", "1")
		if got := detectImageProtocol(); got != protoSixel {
			t.Fatalf("expected protoSixel under WT_SESSION, got %v", got)
		}
		t.Setenv("WT_SESSION", "")
	}

	t.Setenv("KONSOLE_VERSION", "230800")
	if got := detectImageProtocol(); got != protoSixel {
		t.Fatalf("expected protoSixel under KONSOLE_VERSION, got %v", got)
	}
	t.Setenv("KONSOLE_VERSION", "")

	t.Setenv("TERM_PROGRAM", "vscode")
	if got := detectImageProtocol(); got != protoITerm2 {
		t.Fatalf("expected protoITerm2 under vscode, got %v", got)
	}

	t.Setenv("TERM_PROGRAM", "iTerm.app")
	if got := detectImageProtocol(); got != protoITerm2 {
		t.Fatalf("expected protoITerm2 under iTerm.app, got %v", got)
	}

	t.Setenv("KITTY_WINDOW_ID", "1")
	if got := detectImageProtocol(); got != protoKitty {
		t.Fatalf("expected protoKitty under KITTY_WINDOW_ID, got %v", got)
	}

	t.Setenv("CLIPBIN_IMAGE_PROTOCOL", "sixel")
	if got := detectImageProtocol(); got != protoSixel {
		t.Fatalf("expected override protoSixel, got %v", got)
	}
}

func TestRenderNativeImageOverlays(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 24, 18))
	for y := 0; y < 18; y++ {
		for x := 0; x < 24; x++ {
			img.Set(x, y, color.RGBA{R: 120, G: 200, B: 80, A: 255})
		}
	}

	kittyOut, err := renderNativeImageOverlay(img, protoKitty, 20, 10)
	if err != nil || !strings.HasPrefix(kittyOut, "\x1b_Gf=100,a=T,") {
		t.Fatalf("unexpected kitty output: err=%v out=%q", err, kittyOut)
	}

	itermOut, err := renderNativeImageOverlay(img, protoITerm2, 20, 10)
	if err != nil || !strings.HasPrefix(itermOut, "\x1b]1337;File=inline=1;") {
		t.Fatalf("unexpected iterm2 output: err=%v out=%q", err, itermOut)
	}

	sixelOut, err := renderNativeImageOverlay(img, protoSixel, 20, 10)
	if err != nil || !strings.HasPrefix(sixelOut, "\x1bPq") || !strings.HasSuffix(sixelOut, "\x1b\\") {
		t.Fatalf("unexpected sixel output: err=%v out=%q", err, sixelOut)
	}
}

func TestModelZoomAndNativeOverlay(t *testing.T) {
	t.Setenv("CLIPBIN_IMAGE_PROTOCOL", "sixel")
	ctx := context.Background()
	p := clipboard.NewMemoryProvider()

	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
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
	var overlayBuf bytes.Buffer
	m.imageOverlayWriter = &overlayBuf

	// Load clipboard image & history.
	updated, cmd := m.Update(m.loadClipboardCmd()())
	model := updated.(Model)
	updated, previewCmd := model.Update(cmd())
	model = updated.(Model)
	if previewCmd == nil {
		t.Fatal("expected previewCmd")
	}

	// Complete native overlay render -> returns flush cmd.
	updated, flushCmd := model.Update(previewCmd())
	model = updated.(Model)
	if flushCmd == nil || !model.imageOverlayActive {
		t.Fatal("expected flushCmd and imageOverlayActive=true")
	}
	flushCmd()
	if !strings.Contains(overlayBuf.String(), "\x1bPq") {
		t.Fatalf("expected sixel sequence written to overlayBuf, got %q", overlayBuf.String())
	}

	// Press 'z' to toggle zoom mode -> larger cols/rows -> triggers new preview load.
	updated, zoomCmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	model = updated.(Model)
	if !model.previewZoom {
		t.Fatal("expected previewZoom=true after 'z'")
	}
	if zoomCmd == nil {
		t.Fatal("expected preview reload cmd when zooming to larger dimensions")
	}

	// Press 'm' to cycle protocol from sixel -> iterm2.
	updated, modeCmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	model = updated.(Model)
	if model.imageProtocol != protoITerm2 {
		t.Fatalf("expected protoITerm2 after pressing 'm', got %v", model.imageProtocol)
	}
	if modeCmd == nil {
		t.Fatal("expected preview reload cmd after switching protocol")
	}
}
