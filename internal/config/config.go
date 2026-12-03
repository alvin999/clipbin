package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
	"github.com/alvin999/clipbin/internal/transform"
)

// CustomTransformer defines a user-configured regex replacement rule.
type CustomTransformer struct {
	ID          string `toml:"id"`
	Name        string `toml:"name"`
	Description string `toml:"description"`
	Pattern     string `toml:"pattern"`
	Replacement string `toml:"replacement"`
}

// Config holds user preferences loaded from config.toml.
type Config struct {
	MaxHistoryItems    int                 `toml:"max_history_items"`
	HistoryTTLDays     int                 `toml:"history_ttl_days"`
	DefaultMode        string              `toml:"default_mode"`
	DefaultTransformer string              `toml:"default_transformer"`
	QuitOnEnter        bool                `toml:"quit_on_enter"`
	IgnoreKeywords     []string            `toml:"ignore_keywords"`
	CustomTransformers []CustomTransformer `toml:"custom_transformers"`
}

// Default returns a Config populated with sensible defaults.
func Default() Config {
	return Config{
		MaxHistoryItems:    200,
		HistoryTTLDays:     30,
		DefaultMode:        "history",
		DefaultTransformer: "digits-only",
		QuitOnEnter:        false,
	}
}

// DefaultPath returns the OS-specific path to config.toml.
func DefaultPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(base, "clipbin", "config.toml"), nil
}

// Load reads a TOML config file from path, returning Default() if the file does not exist.
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config %q: %w", path, err)
	}
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return cfg, fmt.Errorf("parse config %q: %w", path, err)
	}
	if cfg.MaxHistoryItems <= 0 {
		cfg.MaxHistoryItems = 200
	}
	return cfg, nil
}

// Save writes cfg as TOML to path, creating parent directories if needed.
func Save(path string, cfg Config) error {
	if cfg.MaxHistoryItems <= 0 {
		cfg.MaxHistoryItems = 200
	}
	if cfg.HistoryTTLDays < 0 {
		cfg.HistoryTTLDays = 0
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config dir for %q: %w", path, err)
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return fmt.Errorf("encode config %q: %w", path, err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write config %q: %w", path, err)
	}
	return nil
}

// ApplyToRegistry registers any valid custom regex transformers from cfg into reg.
func (c Config) ApplyToRegistry(reg *transform.Registry) error {
	if reg == nil {
		return nil
	}
	for _, ct := range c.CustomTransformers {
		if ct.ID == "" || ct.Pattern == "" {
			continue
		}
		name := ct.Name
		if name == "" {
			name = ct.ID
		}
		tr, err := transform.NewRegex(ct.ID, name, ct.Description, ct.Pattern, ct.Replacement)
		if err != nil {
			return fmt.Errorf("custom transformer %q: %w", ct.ID, err)
		}
		reg.Register(tr)
	}
	return nil
}
