package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/alvin999/cliptonum/internal/clipboard"
	"github.com/alvin999/cliptonum/internal/storage"
)

// Options configures the background clipboard watcher daemon.
type Options struct {
	MaxItems       int
	TTL            time.Duration
	Debounce       time.Duration
	IgnoreKeywords []string
	ImageCacheDir  string
}

// Daemon watches the system clipboard and persists changes into a storage.Store.
type Daemon struct {
	provider clipboard.Provider
	store    *storage.Store
	opts     Options
}

// New creates a new Daemon instance.
func New(provider clipboard.Provider, store *storage.Store, opts Options) *Daemon {
	if opts.MaxItems <= 0 {
		opts.MaxItems = 200
	}
	if opts.Debounce <= 0 {
		opts.Debounce = 150 * time.Millisecond
	}
	return &Daemon{
		provider: provider,
		store:    store,
		opts:     opts,
	}
}

// Run blocks until ctx is canceled, recording clipboard updates to the store.
func (d *Daemon) Run(ctx context.Context) error {
	if d.provider == nil || d.store == nil {
		return fmt.Errorf("daemon requires valid provider and store")
	}

	// Capture current clipboard content on startup if available.
	if initial, err := d.provider.ReadText(ctx); err == nil {
		d.recordText(initial)
	}

	events, err := d.provider.Watch(ctx)
	if err != nil {
		return fmt.Errorf("watch clipboard: %w", err)
	}

	var pruneTicker *time.Ticker
	var pruneCh <-chan time.Time
	if d.opts.TTL > 0 {
		pruneTicker = time.NewTicker(time.Hour)
		defer pruneTicker.Stop()
		pruneCh = pruneTicker.C
	}

	var lastHash string
	var lastAt time.Time

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-pruneCh:
			_, _ = d.store.PruneExpired(d.opts.TTL)
		case ev, ok := <-events:
			if !ok {
				return nil
			}
			if ev.Err != nil || len(ev.Data) == 0 {
				continue
			}

			sum := sha256.Sum256(ev.Data)
			hash := hex.EncodeToString(sum[:])

			now := time.Now()
			if hash == lastHash && now.Sub(lastAt) < d.opts.Debounce {
				continue
			}
			lastHash = hash
			lastAt = now

			switch ev.Format {
			case clipboard.FormatText:
				d.recordText(string(ev.Data))
			case clipboard.FormatImage:
				d.recordImage(ev.Data)
			}
		}
	}
}

func (d *Daemon) recordImage(pngData []byte) {
	if d.opts.ImageCacheDir == "" {
		return
	}
	hash, filePath, w, h, err := storage.SaveImageCache(d.opts.ImageCacheDir, pngData)
	if err != nil {
		return
	}
	_, _ = d.store.AddImage(hash, filePath, w, h, len(pngData), d.opts.MaxItems)
}

func (d *Daemon) recordText(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	lower := strings.ToLower(text)
	for _, kw := range d.opts.IgnoreKeywords {
		k := strings.TrimSpace(strings.ToLower(kw))
		if k != "" && strings.Contains(lower, k) {
			return
		}
	}
	_, _ = d.store.AddText(text, d.opts.MaxItems)
}

// DefaultPIDPath returns the OS-specific cache path for the daemon PID file.
func DefaultPIDPath() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("resolve user cache dir: %w", err)
	}
	return filepath.Join(base, "cliptonum", "daemon.pid"), nil
}

// WritePID writes the current process ID to pidPath.
func WritePID(pidPath string) error {
	if err := os.MkdirAll(filepath.Dir(pidPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(pidPath, []byte(strconv.Itoa(os.Getpid())), 0o644)
}

// ReadPID reads a PID from pidPath if present.
func ReadPID(pidPath string) (int, error) {
	raw, err := os.ReadFile(pidPath)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(raw)))
}

// RemovePID removes the PID file.
func RemovePID(pidPath string) {
	_ = os.Remove(pidPath)
}
