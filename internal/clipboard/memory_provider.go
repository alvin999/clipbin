package clipboard

import (
	"bytes"
	"context"
	"sync"
)

// MemoryProvider is an in-memory Provider implementation intended for tests and headless runs.
type MemoryProvider struct {
	mu       sync.RWMutex
	text     string
	hasText  bool
	image    []byte
	watchers []chan Event
}

// NewMemoryProvider creates a ready-to-use in-memory clipboard provider.
func NewMemoryProvider() *MemoryProvider {
	return &MemoryProvider{}
}

func (m *MemoryProvider) Name() string {
	return "memory"
}

func (m *MemoryProvider) Capabilities() Capabilities {
	return Capabilities{
		BackendName:   "memory",
		SupportsText:  true,
		SupportsImage: true,
		SupportsWatch: true,
	}
}

func (m *MemoryProvider) ReadText(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if !m.hasText {
		return "", ErrEmpty
	}
	return m.text, nil
}

func (m *MemoryProvider) WriteText(ctx context.Context, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	changed := !m.hasText || m.text != text
	m.text = text
	m.hasText = true
	watchers := append([]chan Event(nil), m.watchers...)
	m.mu.Unlock()

	if changed {
		m.notify(watchers, Event{Format: FormatText, Data: []byte(text)})
	}
	return nil
}

func (m *MemoryProvider) ReadImage(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.image) == 0 {
		return nil, ErrEmpty
	}
	out := make([]byte, len(m.image))
	copy(out, m.image)
	return out, nil
}

func (m *MemoryProvider) WriteImage(ctx context.Context, pngData []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	changed := !bytes.Equal(m.image, pngData)
	m.image = make([]byte, len(pngData))
	copy(m.image, pngData)
	watchers := append([]chan Event(nil), m.watchers...)
	m.mu.Unlock()

	if changed {
		data := make([]byte, len(pngData))
		copy(data, pngData)
		m.notify(watchers, Event{Format: FormatImage, Data: data})
	}
	return nil
}

func (m *MemoryProvider) Watch(ctx context.Context) (<-chan Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ch := make(chan Event, 16)

	m.mu.Lock()
	m.watchers = append(m.watchers, ch)
	m.mu.Unlock()

	go func() {
		<-ctx.Done()
		m.mu.Lock()
		for i, w := range m.watchers {
			if w == ch {
				m.watchers = append(m.watchers[:i], m.watchers[i+1:]...)
				break
			}
		}
		m.mu.Unlock()
		close(ch)
	}()

	return ch, nil
}

func (m *MemoryProvider) notify(watchers []chan Event, ev Event) {
	for _, w := range watchers {
		select {
		case w <- ev:
		default:
			// Drop if the slow consumer buffer is full to avoid blocking writers.
		}
	}
}
