package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"

	"github.com/alvin999/cliptonum/internal/clipboard"
)

var nonDigitsRegex = regexp.MustCompile(`[^0-9]`)

// Run executes the application with the provided clipboard provider and output writer.
func Run(ctx context.Context, provider clipboard.Provider, out io.Writer) error {
	if provider == nil {
		return clipboard.ErrUnavailable
	}

	original, err := provider.ReadText(ctx)
	if err != nil {
		if errors.Is(err, clipboard.ErrEmpty) {
			_, _ = fmt.Fprintln(out, "剪貼簿中沒有文字內容。")
			return nil
		}
		return fmt.Errorf("讀取剪貼簿失敗: %w", err)
	}

	cleaned := nonDigitsRegex.ReplaceAllString(original, "")
	if err := provider.WriteText(ctx, cleaned); err != nil {
		return fmt.Errorf("寫入剪貼簿失敗: %w", err)
	}

	_, _ = fmt.Fprintf(out, "原始字串：%s\n", original)
	_, _ = fmt.Fprintf(out, "處理後字串：%s\n", cleaned)
	_, _ = fmt.Fprintln(out, "已將處理後的字串寫回剪貼簿。")
	return nil
}
