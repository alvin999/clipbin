package daemon

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/alvin999/cliptonum/internal/clipboard"
	"github.com/alvin999/cliptonum/internal/storage"
)

func TestDaemonRecordsClipboardAndIgnoresSensitive(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p := clipboard.NewMemoryProvider()
	st, err := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("storage.Open failed: %v", err)
	}
	defer st.Close()

	d := New(p, st, Options{
		MaxItems:       50,
		Debounce:       20 * time.Millisecond,
		IgnoreKeywords: []string{"SECRET_TOKEN"},
	})

	done := make(chan error, 1)
	go func() {
		done <- d.Run(ctx)
	}()

	// Give Watch a moment to subscribe.
	time.Sleep(30 * time.Millisecond)

	_ = p.WriteText(ctx, "https://example.com")
	_ = p.WriteText(ctx, "my SECRET_TOKEN=12345")
	_ = p.WriteText(ctx, "order-9988")

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		items, err := st.List("")
		if err == nil && len(items) >= 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Daemon.Run returned error: %v", err)
	}

	items, err := st.List("")
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 stored items (sensitive ignored), got %d: %+v", len(items), items)
	}
}
