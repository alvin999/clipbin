package clipboard

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"
)

var (
	// ErrUnavailable indicates that no supported clipboard backend is available on the current system.
	ErrUnavailable = errors.New("clipboard backend unavailable")
	// ErrUnsupported indicates that the current backend does not support the requested operation or format.
	ErrUnsupported = errors.New("clipboard operation unsupported")
	// ErrEmpty indicates that the clipboard currently holds no data for the requested format.
	ErrEmpty = errors.New("clipboard is empty")
)

// Format identifies the MIME-like data format stored in the clipboard.
type Format string

const (
	FormatText  Format = "text/plain"
	FormatImage Format = "image/png"
)

// Capabilities describes what operations a Provider supports at runtime.
type Capabilities struct {
	BackendName   string
	SupportsText  bool
	SupportsImage bool
	SupportsWatch bool
}

// Event represents a clipboard change notification emitted by Watch.
type Event struct {
	Format Format
	Data   []byte
	Err    error
}

// Provider abstracts cross-platform system clipboard operations.
type Provider interface {
	Name() string
	Capabilities() Capabilities
	ReadText(ctx context.Context) (string, error)
	WriteText(ctx context.Context, text string) error
	ReadImage(ctx context.Context) ([]byte, error)
	WriteImage(ctx context.Context, pngData []byte) error
	Watch(ctx context.Context) (<-chan Event, error)
}

// PollWatch implements Watch for backends without native change notifications by polling ReadText.
// It deduplicates consecutive identical values via SHA-256 and respects context cancellation.
func PollWatch(ctx context.Context, interval time.Duration, read func(context.Context) (string, error)) <-chan Event {
	if interval <= 0 {
		interval = 500 * time.Millisecond
	}

	ch := make(chan Event, 4)
	go func() {
		defer close(ch)

		var lastHash [32]byte
		hasLast := false

		// Seed initial state so Watch only emits subsequent changes.
		if initial, err := read(ctx); err == nil {
			lastHash = sha256.Sum256([]byte(initial))
			hasLast = true
		}

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				text, err := read(ctx)
				if err != nil {
					if errors.Is(err, ErrEmpty) || errors.Is(err, context.Canceled) {
						continue
					}
					select {
					case ch <- Event{Err: err}:
					case <-ctx.Done():
						return
					}
					continue
				}

				sum := sha256.Sum256([]byte(text))
				if hasLast && sum == lastHash {
					continue
				}
				lastHash = sum
				hasLast = true

				select {
				case ch <- Event{Format: FormatText, Data: []byte(text)}:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return ch
}
