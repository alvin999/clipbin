package snippets

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"
)

// ErrNotFound is returned when a requested group or snippet does not exist.
var ErrNotFound = errors.New("snippet or group not found")

// Snippet represents a reusable text snippet inside a group.
type Snippet struct {
	ID       string   `toml:"id"`
	Title    string   `toml:"title"`
	Shortcut string   `toml:"shortcut,omitempty"`
	Content  string   `toml:"content"`
	Tags     []string `toml:"tags,omitempty"`
	Pinned   bool     `toml:"pinned,omitempty"`
}

// Group represents a named collection of snippets.
type Group struct {
	ID          string    `toml:"id"`
	Name        string    `toml:"name"`
	Description string    `toml:"description,omitempty"`
	Items       []Snippet `toml:"items"`
}

// Store holds all snippet groups loaded from snippets.toml.
type Store struct {
	Groups []Group `toml:"groups"`
}

// ItemRef pairs a snippet with its owning group index and item index.
type ItemRef struct {
	GroupIndex int
	ItemIndex  int
	Group      Group
	Snippet    Snippet
}

// DefaultPath returns the OS-specific path to snippets.toml.
func DefaultPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(base, "clipbin", "snippets.toml"), nil
}

// Default returns a Store populated with practical starter groups and examples.
func Default() Store {
	return Store{
		Groups: []Group{
			{
				ID:          "personal",
				Name:        "個人常用",
				Description: "Email、聯絡電話與常用個人資料",
				Items: []Snippet{
					{
						ID:       "email-work",
						Title:    "常用 Email",
						Shortcut: "mail",
						Content:  "your.name@example.com",
						Tags:     []string{"聯絡", "Email"},
					},
				},
			},
			{
				ID:          "company",
				Name:        "公司資訊",
				Description: "統一編號、發票抬頭與公司地址",
				Items: []Snippet{
					{
						ID:       "tax-id",
						Title:    "公司統編",
						Shortcut: "ubn",
						Content:  "12345678",
						Tags:     []string{"發票", "統編"},
					},
					{
						ID:       "company-address",
						Title:    "公司地址",
						Shortcut: "addr",
						Content:  "台北市信義區松仁路 100 號 10 樓",
						Tags:     []string{"寄件", "地址"},
					},
				},
			},
			{
				ID:          "bank",
				Name:        "匯款資訊",
				Description: "常用轉帳與請款帳戶",
				Items: []Snippet{
					{
						ID:       "bank-main",
						Title:    "主要匯款帳戶",
						Shortcut: "bank",
						Content:  "銀行：玉山銀行 (808)\n帳號：0123-456-789012\n戶名：範例科技有限公司",
						Tags:     []string{"匯款", "轉帳"},
					},
				},
			},
			{
				ID:          "canned",
				Name:        "罐頭回覆",
				Description: "常見客服與信件快速回覆",
				Items: []Snippet{
					{
						ID:       "ack-received",
						Title:    "收到資料確認",
						Shortcut: "ok",
						Content:  "您好，已收到您提供的資料，我們將盡快確認並回覆您，謝謝！",
						Tags:     []string{"回覆", "確認"},
					},
				},
			},
		},
	}
}

// Load reads snippets from path, returning Default() when the file does not exist.
func Load(path string) (Store, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return Store{}, fmt.Errorf("read snippets %q: %w", path, err)
	}

	var st Store
	if _, err := toml.Decode(string(data), &st); err != nil {
		return Store{}, fmt.Errorf("parse snippets %q: %w", path, err)
	}
	st.normalizeIDs()
	return st, nil
}

// Save writes st as TOML to path, creating parent directories if needed.
func Save(path string, st Store) error {
	st.normalizeIDs()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create snippets dir for %q: %w", path, err)
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(st); err != nil {
		return fmt.Errorf("encode snippets %q: %w", path, err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write snippets %q: %w", path, err)
	}
	return nil
}

func (s *Store) normalizeIDs() {
	usedGroups := make(map[string]struct{}, len(s.Groups))
	for gi := range s.Groups {
		g := &s.Groups[gi]
		g.Name = strings.TrimSpace(g.Name)
		if g.Name == "" {
			g.Name = fmt.Sprintf("群組 %d", gi+1)
		}
		baseID := slugify(g.ID)
		if baseID == "" {
			baseID = slugify(g.Name)
		}
		if baseID == "" {
			baseID = fmt.Sprintf("group-%d", gi+1)
		}
		g.ID = uniqueID(baseID, usedGroups)
		usedGroups[g.ID] = struct{}{}

		usedItems := make(map[string]struct{}, len(g.Items))
		for ii := range g.Items {
			item := &g.Items[ii]
			item.Title = strings.TrimSpace(item.Title)
			item.Shortcut = strings.TrimSpace(item.Shortcut)
			itemBase := slugify(item.ID)
			if itemBase == "" {
				itemBase = slugify(item.Shortcut)
			}
			if itemBase == "" {
				itemBase = slugify(item.Title)
			}
			if itemBase == "" {
				itemBase = fmt.Sprintf("item-%d", ii+1)
			}
			item.ID = uniqueID(itemBase, usedItems)
			usedItems[item.ID] = struct{}{}
		}
	}
}

func uniqueID(base string, used map[string]struct{}) string {
	if _, exists := used[base]; !exists {
		return base
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s-%d", base, n)
		if _, exists := used[candidate]; !exists {
			return candidate
		}
	}
}

func slugify(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return ""
	}
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		case unicode.IsSpace(r) || r == '-' || r == '_':
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// FindByKey finds a snippet by exact shortcut (case-insensitive) or by ID.
func (s Store) FindByKey(key string) (Group, Snippet, bool) {
	k := strings.TrimSpace(key)
	if k == "" {
		return Group{}, Snippet{}, false
	}
	for _, g := range s.Groups {
		for _, item := range g.Items {
			if item.Shortcut != "" && strings.EqualFold(item.Shortcut, k) {
				return g, item, true
			}
		}
	}
	for _, g := range s.Groups {
		for _, item := range g.Items {
			if strings.EqualFold(item.ID, k) {
				return g, item, true
			}
		}
	}
	return Group{}, Snippet{}, false
}

// ItemsInGroup returns snippets in the specified groupIndex, or across all groups when groupIndex < 0.
// When query is non-empty, items are filtered by title, shortcut, tags, content, or group name.
// Item order is preserved so 1-9 slot positions stay predictable.
func (s Store) ItemsInGroup(groupIndex int, query string) []ItemRef {
	q := strings.TrimSpace(strings.ToLower(query))
	var out []ItemRef

	for gi, g := range s.Groups {
		if groupIndex >= 0 && gi != groupIndex {
			continue
		}
		for ii, item := range g.Items {
			if q == "" || matchesSnippet(g, item, q) {
				out = append(out, ItemRef{
					GroupIndex: gi,
					ItemIndex:  ii,
					Group:      g,
					Snippet:    item,
				})
			}
		}
	}
	return out
}

func matchesSnippet(g Group, item Snippet, q string) bool {
	if strings.Contains(strings.ToLower(item.Title), q) ||
		strings.Contains(strings.ToLower(item.Shortcut), q) ||
		strings.Contains(strings.ToLower(item.Content), q) ||
		strings.Contains(strings.ToLower(g.Name), q) {
		return true
	}
	for _, tag := range item.Tags {
		if strings.Contains(strings.ToLower(tag), q) {
			return true
		}
	}
	return false
}

// AddGroup appends a new group and returns it.
func (s *Store) AddGroup(name, description string) (Group, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Group{}, errors.New("群組名稱不可為空")
	}
	g := Group{
		ID:          slugify(name),
		Name:        name,
		Description: strings.TrimSpace(description),
	}
	s.Groups = append(s.Groups, g)
	s.normalizeIDs()
	return s.Groups[len(s.Groups)-1], nil
}

// RenameGroup updates the name and description of the group at groupIndex.
func (s *Store) RenameGroup(groupIndex int, name, description string) error {
	if groupIndex < 0 || groupIndex >= len(s.Groups) {
		return ErrNotFound
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("群組名稱不可為空")
	}
	s.Groups[groupIndex].Name = name
	s.Groups[groupIndex].Description = strings.TrimSpace(description)
	return nil
}

// DeleteGroup removes the group at groupIndex.
func (s *Store) DeleteGroup(groupIndex int) error {
	if groupIndex < 0 || groupIndex >= len(s.Groups) {
		return ErrNotFound
	}
	s.Groups = append(s.Groups[:groupIndex], s.Groups[groupIndex+1:]...)
	return nil
}

// AddSnippet appends a snippet to the group at groupIndex.
func (s *Store) AddSnippet(groupIndex int, item Snippet) (Snippet, error) {
	if groupIndex < 0 || groupIndex >= len(s.Groups) {
		return Snippet{}, ErrNotFound
	}
	item.Title = strings.TrimSpace(item.Title)
	item.Shortcut = strings.TrimSpace(item.Shortcut)
	if item.Title == "" {
		return Snippet{}, errors.New("片段標題不可為空")
	}
	if item.Content == "" {
		return Snippet{}, errors.New("片段內容不可為空")
	}
	g := &s.Groups[groupIndex]
	g.Items = append(g.Items, item)
	s.normalizeIDs()
	return g.Items[len(g.Items)-1], nil
}

// UpdateSnippet updates the snippet at (groupIndex, itemIndex), optionally moving it to targetGroupIndex.
func (s *Store) UpdateSnippet(groupIndex, itemIndex, targetGroupIndex int, item Snippet) (int, int, error) {
	if groupIndex < 0 || groupIndex >= len(s.Groups) {
		return groupIndex, itemIndex, ErrNotFound
	}
	src := &s.Groups[groupIndex]
	if itemIndex < 0 || itemIndex >= len(src.Items) {
		return groupIndex, itemIndex, ErrNotFound
	}
	if targetGroupIndex < 0 || targetGroupIndex >= len(s.Groups) {
		return groupIndex, itemIndex, ErrNotFound
	}
	item.Title = strings.TrimSpace(item.Title)
	item.Shortcut = strings.TrimSpace(item.Shortcut)
	if item.Title == "" {
		return groupIndex, itemIndex, errors.New("片段標題不可為空")
	}
	if item.Content == "" {
		return groupIndex, itemIndex, errors.New("片段內容不可為空")
	}
	if item.ID == "" {
		item.ID = src.Items[itemIndex].ID
	}

	if targetGroupIndex == groupIndex {
		src.Items[itemIndex] = item
		s.normalizeIDs()
		return groupIndex, itemIndex, nil
	}

	src.Items = append(src.Items[:itemIndex], src.Items[itemIndex+1:]...)
	dst := &s.Groups[targetGroupIndex]
	dst.Items = append(dst.Items, item)
	newIdx := len(dst.Items) - 1
	s.normalizeIDs()
	return targetGroupIndex, newIdx, nil
}

// DeleteSnippet removes the snippet at (groupIndex, itemIndex).
func (s *Store) DeleteSnippet(groupIndex, itemIndex int) error {
	if groupIndex < 0 || groupIndex >= len(s.Groups) {
		return ErrNotFound
	}
	g := &s.Groups[groupIndex]
	if itemIndex < 0 || itemIndex >= len(g.Items) {
		return ErrNotFound
	}
	g.Items = append(g.Items[:itemIndex], g.Items[itemIndex+1:]...)
	return nil
}

// MoveSnippet swaps the snippet at (groupIndex, itemIndex) by delta (-1 or +1) to adjust 1-9 slot order.
func (s *Store) MoveSnippet(groupIndex, itemIndex, delta int) (int, bool) {
	if groupIndex < 0 || groupIndex >= len(s.Groups) || delta == 0 {
		return itemIndex, false
	}
	items := s.Groups[groupIndex].Items
	if itemIndex < 0 || itemIndex >= len(items) {
		return itemIndex, false
	}
	target := itemIndex + delta
	if target < 0 || target >= len(items) {
		return itemIndex, false
	}
	items[itemIndex], items[target] = items[target], items[itemIndex]
	return target, true
}
