package clipboard

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestMemoryProviderTextAndImage(t *testing.T) {
	ctx := context.Background()
	p := NewMemoryProvider()

	if _, err := p.ReadText(ctx); !errors.Is(err, ErrEmpty) {
		t.Fatalf("expected ErrEmpty for initial text, got %v", err)
	}
	if _, err := p.ReadImage(ctx); !errors.Is(err, ErrEmpty) {
		t.Fatalf("expected ErrEmpty for initial image, got %v", err)
	}

	if err := p.WriteText(ctx, "TW-456,789-A"); err != nil {
		t.Fatalf("WriteText failed: %v", err)
	}
	got, err := p.ReadText(ctx)
	if err != nil {
		t.Fatalf("ReadText failed: %v", err)
	}
	if got != "TW-456,789-A" {
		t.Fatalf("unexpected text: got %q, want %q", got, "TW-456,789-A")
	}

	img := []byte{0x89, 0x50, 0x4E, 0x47}
	if err := p.WriteImage(ctx, img); err != nil {
		t.Fatalf("WriteImage failed: %v", err)
	}
	gotImg, err := p.ReadImage(ctx)
	if err != nil {
		t.Fatalf("ReadImage failed: %v", err)
	}
	if string(gotImg) != string(img) {
		t.Fatalf("unexpected image bytes: got %v, want %v", gotImg, img)
	}
}

func TestMemoryProviderWatch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p := NewMemoryProvider()
	ch, err := p.Watch(ctx)
	if err != nil {
		t.Fatalf("Watch failed: %v", err)
	}

	if err := p.WriteText(ctx, "hello"); err != nil {
		t.Fatalf("WriteText failed: %v", err)
	}
	// Duplicate write should not emit a second event.
	if err := p.WriteText(ctx, "hello"); err != nil {
		t.Fatalf("WriteText duplicate failed: %v", err)
	}
	if err := p.WriteText(ctx, "world"); err != nil {
		t.Fatalf("WriteText second value failed: %v", err)
	}

	ev1 := <-ch
	if ev1.Format != FormatText || string(ev1.Data) != "hello" {
		t.Fatalf("unexpected first event: %+v", ev1)
	}
	ev2 := <-ch
	if ev2.Format != FormatText || string(ev2.Data) != "world" {
		t.Fatalf("unexpected second event: %+v", ev2)
	}

	cancel()
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("expected watch channel to close after cancel")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for watch channel to close")
	}
}

func TestPollWatchDeduplicates(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	values := []string{"init", "init", "changed", "changed", "final"}
	var idx atomic.Int32

	ch := PollWatch(ctx, 15*time.Millisecond, func(context.Context) (string, error) {
		i := int(idx.Add(1)) - 1
		if i >= len(values) {
			return values[len(values)-1], nil
		}
		return values[i], nil
	})

	var received []string
	deadline := time.After(500 * time.Millisecond)
	for len(received) < 2 {
		select {
		case ev := <-ch:
			if ev.Err != nil {
				t.Fatalf("unexpected PollWatch error: %v", ev.Err)
			}
			received = append(received, string(ev.Data))
		case <-deadline:
			t.Fatalf("timed out waiting for PollWatch events, got %v", received)
		}
	}

	if received[0] != "changed" || received[1] != "final" {
		t.Fatalf("unexpected PollWatch sequence: %v", received)
	}
}

func TestCommandProviderCapabilities(t *testing.T) {
	p := newCommandProvider(CommandSpec{
		Name:         "test-wayland",
		ReadTextCmd:  []string{"wl-paste"},
		WriteTextCmd: []string{"wl-copy"},
	})
	caps := p.Capabilities()
	if !caps.SupportsText || caps.SupportsImage || !caps.SupportsWatch {
		t.Fatalf("unexpected capabilities: %+v", caps)
	}
	if err := p.WriteImage(context.Background(), []byte("png")); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("expected ErrUnsupported for missing image command, got %v", err)
	}
}
