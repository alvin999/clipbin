package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/alvin999/cliptonum/internal/clipboard"
	bolt "go.etcd.io/bbolt"
)

var (
	entriesBucket = []byte("entries")
	hashIndex     = []byte("hash_index")
)

// ErrNotFound is returned when a requested history entry does not exist.
var ErrNotFound = errors.New("history entry not found")

// Entry represents a persisted clipboard history item.
type Entry struct {
	ID          string           `json:"id"`
	Format      clipboard.Format `json:"format"`
	Content     string           `json:"content,omitempty"`
	ImagePath   string           `json:"image_path,omitempty"`
	ImageWidth  int              `json:"image_width,omitempty"`
	ImageHeight int              `json:"image_height,omitempty"`
	ByteSize    int              `json:"byte_size,omitempty"`
	Hash        string           `json:"hash"`
	Pinned      bool             `json:"pinned"`
	UseCount    int              `json:"use_count"`
	CreatedAt   time.Time        `json:"created_at"`
	LastUsedAt  time.Time        `json:"last_used_at"`
}

// Store persists clipboard history entries using bbolt.
type Store struct {
	db *bolt.DB
}

// DefaultDBPath returns the OS-appropriate path for the cliptonum history database.
func DefaultDBPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(base, "cliptonum", "history.db"), nil
}

// Open opens or creates a bbolt-backed clipboard history store at dbPath.
func Open(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	db, err := bolt.Open(dbPath, 0o600, &bolt.Options{Timeout: 2 * time.Second})
	if err != nil {
		return nil, fmt.Errorf("open bbolt db: %w", err)
	}

	if err := db.Update(func(tx *bolt.Tx) error {
		if _, err := tx.CreateBucketIfNotExists(entriesBucket); err != nil {
			return err
		}
		_, err := tx.CreateBucketIfNotExists(hashIndex)
		return err
	}); err != nil {
		_ = db.Close()
		return nil, err
	}

	return &Store{db: db}, nil
}

// Close closes the underlying database.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// AddText records a text entry, deduplicating by SHA-256 and pruning unpinned entries beyond maxItems.
func (s *Store) AddText(text string, maxItems int) (Entry, error) {
	if text == "" {
		return Entry{}, errors.New("cannot store empty text")
	}
	sum := sha256.Sum256([]byte(text))
	hash := hex.EncodeToString(sum[:])

	return s.upsert(Entry{
		Format:   clipboard.FormatText,
		Content:  text,
		ByteSize: len(text),
		Hash:     hash,
	}, maxItems)
}

// AddImage records an image metadata entry referencing an external cached PNG file.
func (s *Store) AddImage(hash, imagePath string, width, height, byteSize, maxItems int) (Entry, error) {
	if hash == "" || imagePath == "" {
		return Entry{}, errors.New("image hash and path are required")
	}
	return s.upsert(Entry{
		Format:      clipboard.FormatImage,
		ImagePath:   imagePath,
		ImageWidth:  width,
		ImageHeight: height,
		ByteSize:    byteSize,
		Hash:        hash,
	}, maxItems)
}

func (s *Store) upsert(candidate Entry, maxItems int) (Entry, error) {
	var saved Entry
	now := time.Now().UTC()

	err := s.db.Update(func(tx *bolt.Tx) error {
		eb := tx.Bucket(entriesBucket)
		hb := tx.Bucket(hashIndex)

		if existingID := hb.Get([]byte(candidate.Hash)); existingID != nil {
			if raw := eb.Get(existingID); raw != nil {
				var existing Entry
				if err := json.Unmarshal(raw, &existing); err == nil {
					existing.UseCount++
					existing.LastUsedAt = now
					if candidate.ImagePath != "" {
						existing.ImagePath = candidate.ImagePath
					}
					if err := putEntry(eb, hb, existing); err != nil {
						return err
					}
					saved = existing
					return nil
				}
			}
		}

		seq, err := eb.NextSequence()
		if err != nil {
			return err
		}
		candidate.ID = fmt.Sprintf("%d-%s", seq, candidate.Hash[:8])
		candidate.UseCount = 1
		candidate.CreatedAt = now
		candidate.LastUsedAt = now

		if err := putEntry(eb, hb, candidate); err != nil {
			return err
		}
		saved = candidate

		if maxItems > 0 {
			if err := pruneOverflowTx(eb, hb, maxItems); err != nil {
				return err
			}
		}
		return nil
	})

	return saved, err
}

// List returns entries matching query, ordered with pinned items first and most recently used at the top.
func (s *Store) List(query string) ([]Entry, error) {
	q := strings.TrimSpace(strings.ToLower(query))
	var out []Entry

	err := s.db.View(func(tx *bolt.Tx) error {
		eb := tx.Bucket(entriesBucket)
		return eb.ForEach(func(_, v []byte) error {
			var e Entry
			if err := json.Unmarshal(v, &e); err != nil {
				return nil
			}
			if q == "" || matchesQuery(e, q) {
				out = append(out, e)
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}

	sortEntries(out)
	return out, nil
}

// TogglePin flips the Pinned flag of the entry with the given ID.
func (s *Store) TogglePin(id string) (Entry, error) {
	var updated Entry
	err := s.db.Update(func(tx *bolt.Tx) error {
		eb := tx.Bucket(entriesBucket)
		hb := tx.Bucket(hashIndex)
		raw := eb.Get([]byte(id))
		if raw == nil {
			return ErrNotFound
		}
		if err := json.Unmarshal(raw, &updated); err != nil {
			return err
		}
		updated.Pinned = !updated.Pinned
		return putEntry(eb, hb, updated)
	})
	return updated, err
}

// Delete removes a single entry by ID.
func (s *Store) Delete(id string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		eb := tx.Bucket(entriesBucket)
		hb := tx.Bucket(hashIndex)
		raw := eb.Get([]byte(id))
		if raw == nil {
			return ErrNotFound
		}
		var e Entry
		if err := json.Unmarshal(raw, &e); err == nil {
			_ = hb.Delete([]byte(e.Hash))
		}
		return eb.Delete([]byte(id))
	})
}

// ClearUnpinned removes all non-pinned entries and returns the number of deleted items.
func (s *Store) ClearUnpinned() (int, error) {
	deleted := 0
	err := s.db.Update(func(tx *bolt.Tx) error {
		eb := tx.Bucket(entriesBucket)
		hb := tx.Bucket(hashIndex)

		var toDelete []Entry
		_ = eb.ForEach(func(_, v []byte) error {
			var e Entry
			if err := json.Unmarshal(v, &e); err == nil && !e.Pinned {
				toDelete = append(toDelete, e)
			}
			return nil
		})

		for _, e := range toDelete {
			_ = hb.Delete([]byte(e.Hash))
			if err := eb.Delete([]byte(e.ID)); err != nil {
				return err
			}
			deleted++
		}
		return nil
	})
	return deleted, err
}

// PruneExpired deletes unpinned entries older than ttl.
func (s *Store) PruneExpired(ttl time.Duration) (int, error) {
	if ttl <= 0 {
		return 0, nil
	}
	cutoff := time.Now().UTC().Add(-ttl)
	deleted := 0

	err := s.db.Update(func(tx *bolt.Tx) error {
		eb := tx.Bucket(entriesBucket)
		hb := tx.Bucket(hashIndex)

		var toDelete []Entry
		_ = eb.ForEach(func(_, v []byte) error {
			var e Entry
			if err := json.Unmarshal(v, &e); err == nil && !e.Pinned && e.LastUsedAt.Before(cutoff) {
				toDelete = append(toDelete, e)
			}
			return nil
		})

		for _, e := range toDelete {
			_ = hb.Delete([]byte(e.Hash))
			if err := eb.Delete([]byte(e.ID)); err != nil {
				return err
			}
			deleted++
		}
		return nil
	})
	return deleted, err
}

func putEntry(eb, hb *bolt.Bucket, e Entry) error {
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err := eb.Put([]byte(e.ID), raw); err != nil {
		return err
	}
	return hb.Put([]byte(e.Hash), []byte(e.ID))
}

func pruneOverflowTx(eb, hb *bolt.Bucket, maxItems int) error {
	var unpinned []Entry
	_ = eb.ForEach(func(_, v []byte) error {
		var e Entry
		if err := json.Unmarshal(v, &e); err == nil && !e.Pinned {
			unpinned = append(unpinned, e)
		}
		return nil
	})
	if len(unpinned) <= maxItems {
		return nil
	}

	sort.Slice(unpinned, func(i, j int) bool {
		return unpinned[i].LastUsedAt.Before(unpinned[j].LastUsedAt)
	})
	excess := len(unpinned) - maxItems
	for i := 0; i < excess; i++ {
		_ = hb.Delete([]byte(unpinned[i].Hash))
		if err := eb.Delete([]byte(unpinned[i].ID)); err != nil {
			return err
		}
	}
	return nil
}

func matchesQuery(e Entry, q string) bool {
	if e.Format == clipboard.FormatImage {
		return strings.Contains("image png 圖片", q) || strings.Contains(strings.ToLower(e.ImagePath), q)
	}
	return strings.Contains(strings.ToLower(e.Content), q)
}

func sortEntries(entries []Entry) {
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Pinned != entries[j].Pinned {
			return entries[i].Pinned
		}
		if !entries[i].LastUsedAt.Equal(entries[j].LastUsedAt) {
			return entries[i].LastUsedAt.After(entries[j].LastUsedAt)
		}
		return entries[i].ID > entries[j].ID
	})
}
