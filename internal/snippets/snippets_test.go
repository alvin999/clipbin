package snippets

import (
	"path/filepath"
	"testing"
)

func TestLoadReturnsDefaultWhenMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snippets.toml")
	st, err := Load(path)
	if err != nil {
		t.Fatalf("Load missing file error: %v", err)
	}
	if len(st.Groups) < 3 {
		t.Fatalf("expected default groups, got %d", len(st.Groups))
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "snippets.toml")
	want := Store{
		Groups: []Group{
			{
				ID:   "company",
				Name: "公司資訊",
				Items: []Snippet{
					{
						ID:       "tax-id",
						Title:    "公司統編",
						Shortcut: "ubn",
						Content:  "12345678",
						Tags:     []string{"發票", "統編"},
					},
				},
			},
		},
	}

	if err := Save(path, want); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(got.Groups) != 1 || len(got.Groups[0].Items) != 1 {
		t.Fatalf("unexpected loaded store: %+v", got)
	}
	if got.Groups[0].Items[0].Shortcut != "ubn" || got.Groups[0].Items[0].Content != "12345678" {
		t.Fatalf("unexpected snippet content: %+v", got.Groups[0].Items[0])
	}
}

func TestFindByKeyAndSearch(t *testing.T) {
	st := Default()
	g, s, ok := st.FindByKey("UBN")
	if !ok {
		t.Fatal("expected FindByKey('UBN') to succeed")
	}
	if g.ID != "company" || s.Content != "12345678" {
		t.Fatalf("unexpected FindByKey result: group=%+v item=%+v", g, s)
	}

	refs := st.ItemsInGroup(-1, "玉山")
	if len(refs) != 1 || refs[0].Snippet.Shortcut != "bank" {
		t.Fatalf("expected bank snippet match, got %+v", refs)
	}
}

func TestCRUDAndMoveSnippet(t *testing.T) {
	st := Store{}
	if _, err := st.AddGroup("客服", "常用回覆"); err != nil {
		t.Fatalf("AddGroup failed: %v", err)
	}
	if _, err := st.AddSnippet(0, Snippet{Title: "第一則", Shortcut: "r1", Content: "內容一"}); err != nil {
		t.Fatalf("AddSnippet 1 failed: %v", err)
	}
	if _, err := st.AddSnippet(0, Snippet{Title: "第二則", Shortcut: "r2", Content: "內容二"}); err != nil {
		t.Fatalf("AddSnippet 2 failed: %v", err)
	}

	newIdx, ok := st.MoveSnippet(0, 1, -1)
	if !ok || newIdx != 0 {
		t.Fatalf("expected MoveSnippet to index 0, got %d (ok=%v)", newIdx, ok)
	}
	if st.Groups[0].Items[0].Title != "第二則" {
		t.Fatalf("expected 第二則 at index 0, got %q", st.Groups[0].Items[0].Title)
	}

	if err := st.DeleteSnippet(0, 0); err != nil {
		t.Fatalf("DeleteSnippet failed: %v", err)
	}
	if len(st.Groups[0].Items) != 1 || st.Groups[0].Items[0].Title != "第一則" {
		t.Fatalf("unexpected items after delete: %+v", st.Groups[0].Items)
	}
}
