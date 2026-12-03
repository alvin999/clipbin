package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alvin999/clipbin/internal/transform"
)

func TestLoadMissingReturnsDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "nonexistent.toml"))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.MaxHistoryItems != 200 || cfg.DefaultTransformer != "digits-only" || cfg.QuitOnEnter {
		t.Fatalf("unexpected default config: %+v", cfg)
	}
}

func TestLoadAndApplyCustomTransformers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	content := `
max_history_items = 500
history_ttl_days = 14
default_transformer = "strip-hyphens"
ignore_keywords = ["PASSWORD", "API_KEY"]

[[custom_transformers]]
id = "strip-hyphens"
name = "移除連字號"
description = "移除所有 -"
pattern = "-"
replacement = ""
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.MaxHistoryItems != 500 || cfg.HistoryTTLDays != 14 || len(cfg.IgnoreKeywords) != 2 {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}

	reg := transform.NewDefaultRegistry()
	if err := cfg.ApplyToRegistry(reg); err != nil {
		t.Fatalf("ApplyToRegistry failed: %v", err)
	}
	tr, ok := reg.Get("strip-hyphens")
	if !ok {
		t.Fatal("expected custom transformer strip-hyphens to be registered")
	}
	got, err := tr.Transform("123-456-789")
	if err != nil || got != "123456789" {
		t.Fatalf("unexpected custom transform output: %q (err=%v)", got, err)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.toml")
	want := Config{
		MaxHistoryItems:    350,
		HistoryTTLDays:     15,
		DefaultMode:        "transform",
		DefaultTransformer: "trim",
		QuitOnEnter:        true,
		IgnoreKeywords:     []string{"PASSWORD", "TOKEN"},
		CustomTransformers: []CustomTransformer{
			{
				ID:          "strip-space",
				Name:        "去空白",
				Description: "移除空白",
				Pattern:     "\\s+",
				Replacement: "",
			},
		},
	}

	if err := Save(path, want); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load after Save failed: %v", err)
	}
	if got.MaxHistoryItems != want.MaxHistoryItems ||
		got.HistoryTTLDays != want.HistoryTTLDays ||
		got.DefaultMode != want.DefaultMode ||
		got.DefaultTransformer != want.DefaultTransformer ||
		got.QuitOnEnter != want.QuitOnEnter ||
		len(got.IgnoreKeywords) != len(want.IgnoreKeywords) ||
		len(got.CustomTransformers) != len(want.CustomTransformers) {
		t.Fatalf("round-trip mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}
}
