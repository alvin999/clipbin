package shortcut

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// Action defines what a global shortcut launches.
type Action string

const (
	// ActionTUI launches the interactive clipbin TUI.
	ActionTUI Action = "tui"
	// ActionApply runs a specific transformer silently against the clipboard.
	ActionApply Action = "apply"
)

// Request describes a shortcut binding request.
type Request struct {
	Action          Action
	TransformerID   string
	TransformerName string
	Key             string // Single ASCII letter (A-Z) or digit (0-9).
	FocusMode       bool   // Launch TUI via Windows Terminal Focus Mode (borderless, no tabs).
}

// Result describes the outcome of a shortcut operation.
type Result struct {
	Message      string
	Hotkey       string
	ShortcutPath string
	CommandHint  string
}

var (
	// ErrInvalidKey is returned when the requested shortcut key is not a single A-Z or 0-9 character.
	ErrInvalidKey = errors.New("快速鍵僅支援單一英文字母 (A-Z) 或數字 (0-9)")
	// ErrInvalidAction is returned when the requested action or transformer ID is invalid.
	ErrInvalidAction = errors.New("無效的快速鍵動作或轉換器 ID")
)

// NormalizeKey validates and uppercases a single A-Z or 0-9 key.
func NormalizeKey(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) != 1 {
		return "", ErrInvalidKey
	}
	r := unicode.ToUpper(rune(trimmed[0]))
	if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
		return string(r), nil
	}
	return "", ErrInvalidKey
}

// ValidateRequest checks that the request fields are safe and well-formed.
func ValidateRequest(req Request) (Request, error) {
	key, err := NormalizeKey(req.Key)
	if err != nil {
		return req, err
	}
	req.Key = key

	switch req.Action {
	case ActionTUI:
		req.TransformerID = ""
	case ActionApply:
		id := strings.TrimSpace(req.TransformerID)
		if id == "" || !isSafeID(id) {
			return req, ErrInvalidAction
		}
		req.TransformerID = id
		req.FocusMode = false
	default:
		return req, ErrInvalidAction
	}
	return req, nil
}

func isSafeID(id string) bool {
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func shortcutFileName(req Request) string {
	if req.Action == ActionApply {
		return fmt.Sprintf("clipbin-%s.lnk", req.TransformerID)
	}
	return "clipbin.lnk"
}
