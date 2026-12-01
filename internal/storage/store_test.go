package storage

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alvin999/cliptonum/internal/clipboard"
)

func TestStoreLifecycleDeduplicateAndPrune(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "history.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	e1, err := st.AddText("first", 3)
	if err != nil {
		t.Fatalf("AddText first failed: %v", err)
	}
	if _, err := st.TogglePin(e1.ID); err != nil {
		t.Fatalf("TogglePin failed: %v", err)
	}

	// Duplicate text should increment UseCount instead of creating a new entry.
	dup, err := st.AddText("first", 3)
	if err != nil {
		t.Fatalf("AddText duplicate failed: %v", err)
	}
	if dup.ID != e1.ID || dup.UseCount != 2 || !dup.Pinned {
		t.Fatalf("unexpected duplicate merge result: %+v", dup)
	}

	// Add 4 unpinned items with maxItems=2 -> only 2 unpinned + 1 pinned should remain.
	for _, s := range []string{"u1", "u2", "u3", "u4"} {
		time.Sleep(2 * time.Millisecond)
		if _, err := st.AddText(s, 2); err != nil {
			t.Fatalf("AddText %q failed: %v", s, err)
		}
	}

	items, err := st.List("")
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 entries (1 pinned + 2 unpinned), got %d", len(items))
	}
	if !items[0].Pinned || items[0].Content != "first" {
		t.Fatalf("expected pinned entry first, got %+v", items[0])
	}

	// Filter query.
	filtered, err := st.List("u4")
	if err != nil {
		t.Fatalf("List filtered failed: %v", err)
	}
	if len(filtered) != 1 || filtered[0].Content != "u4" {
		t.Fatalf("unexpected filtered result: %+v", filtered)
	}

	// Clear unpinned.
	cleared, err := st.ClearUnpinned()
	if err != nil {
		t.Fatalf("ClearUnpinned failed: %v", err)
	}
	if cleared != 2 {
		t.Fatalf("expected 2 cleared entries, got %d", cleared)
	}

	remaining, err := st.List("")
	if err != nil {
		t.Fatalf("List after clear failed: %v", err)
	}
	if len(remaining) != 1 || remaining[0].ID != e1.ID {
		t.Fatalf("expected only pinned entry remaining, got %+v", remaining)
	}
}

func TestSaveImageCacheAndStoreAddImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 12, 8))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode failed: %v", err)
	}

	cacheDir := filepath.Join(t.TempDir(), "images")
	hash, filePath, w, h, err := SaveImageCache(cacheDir, buf.Bytes())
	if err != nil {
		t.Fatalf("SaveImageCache failed: %v", err)
	}
	if w != 12 || h != 8 || hash == "" {
		t.Fatalf("unexpected image metadata: w=%d h=%d hash=%s", w, h, hash)
	}
	if _, err := os.Stat(filePath); err != nil {
		t.Fatalf("cached image file missing: %v", err)
	}

	st, err := Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	entry, err := st.AddImage(hash, filePath, w, h, buf.Len(), 10)
	if err != nil {
		t.Fatalf("AddImage failed: %v", err)
	}
	if entry.Format != clipboard.FormatImage || entry.ImageWidth != 12 || entry.ImageHeight != 8 {
		t.Fatalf("unexpected image entry: %+v", entry)
	}
}
