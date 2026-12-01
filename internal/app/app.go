package app

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/alvin999/cliptonum/internal/clipboard"
	"github.com/alvin999/cliptonum/internal/transform"
	"github.com/alvin999/cliptonum/internal/tui"
	tea "github.com/charmbracelet/bubbletea"
)

// Run dispatches CLI subcommands or launches the interactive TUI when no arguments are given.
func Run(ctx context.Context, args []string, provider clipboard.Provider, out io.Writer) error {
	if provider == nil {
		return clipboard.ErrUnavailable
	}

	if len(args) == 0 {
		return runTUI(ctx, provider)
	}

	switch args[0] {
	case "tui":
		return runTUI(ctx, provider)
	case "clean", "-n", "--digits":
		return runClean(ctx, provider, out)
	case "help", "-h", "--help":
		printHelp(out)
		return nil
	default:
		return fmt.Errorf("未知的指令 %q（執行 cliptonum help 查看用法）", args[0])
	}
}

func runTUI(ctx context.Context, provider clipboard.Provider) error {
	model := tui.NewModel(ctx, provider, transform.NewDefaultRegistry())
	prog := tea.NewProgram(model, tea.WithAltScreen())
	_, err := prog.Run()
	return err
}

func runClean(ctx context.Context, provider clipboard.Provider, out io.Writer) error {
	original, err := provider.ReadText(ctx)
	if err != nil {
		if errors.Is(err, clipboard.ErrEmpty) {
			_, _ = fmt.Fprintln(out, "剪貼簿中沒有文字內容。")
			return nil
		}
		return fmt.Errorf("讀取剪貼簿失敗: %w", err)
	}

	reg := transform.NewDefaultRegistry()
	digits, _ := reg.Get("digits-only")
	cleaned, err := digits.Transform(original)
	if err != nil {
		return fmt.Errorf("轉換失敗: %w", err)
	}

	if err := provider.WriteText(ctx, cleaned); err != nil {
		return fmt.Errorf("寫入剪貼簿失敗: %w", err)
	}

	_, _ = fmt.Fprintf(out, "原始字串：%s\n", original)
	_, _ = fmt.Fprintf(out, "處理後字串：%s\n", cleaned)
	_, _ = fmt.Fprintln(out, "已將處理後的字串寫回剪貼簿。")
	return nil
}

func printHelp(out io.Writer) {
	_, _ = fmt.Fprintln(out, `cliptonum - 跨平台 TUI 剪貼簿轉換與管理工具

用法:
  cliptonum              直接啟動互動式 TUI 介面
  cliptonum clean | -n   快速移除剪貼簿中的非數字字元並寫回
  cliptonum help         顯示此說明訊息`)
}
