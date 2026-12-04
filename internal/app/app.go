package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/alvin999/clipbin/internal/clipboard"
	"github.com/alvin999/clipbin/internal/config"
	"github.com/alvin999/clipbin/internal/daemon"
	"github.com/alvin999/clipbin/internal/instance"
	"github.com/alvin999/clipbin/internal/snippets"
	"github.com/alvin999/clipbin/internal/storage"
	"github.com/alvin999/clipbin/internal/transform"
	"github.com/alvin999/clipbin/internal/tui"
	tea "github.com/charmbracelet/bubbletea"
)

// ShouldFastFocus reports whether args represent a single-instance TUI launch
// that can attempt an early focus wakeup before initializing clipboard or config.
func ShouldFastFocus(args []string) bool {
	if len(args) == 0 {
		return true
	}
	switch args[0] {
	case "--mode":
		return len(args) >= 2 && args[1] != ""
	case "tui":
		for _, a := range args[1:] {
			if a == "--new" {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// Run dispatches CLI subcommands or launches the interactive TUI when no arguments are given.
func Run(ctx context.Context, args []string, provider clipboard.Provider, out io.Writer) error {
	if provider == nil {
		return clipboard.ErrUnavailable
	}

	cfg := loadConfigOrDefault()

	if len(args) == 0 {
		return runTUI(ctx, provider, cfg, false)
	}

	switch args[0] {
	case "--new":
		return runTUI(ctx, provider, cfg, true)
	case "--mode":
		if len(args) < 2 || args[1] == "" {
			return fmt.Errorf("請指定啟動模式（history / snippets / transform）")
		}
		cfg.DefaultMode = args[1]
		return runTUI(ctx, provider, cfg, false)
	case "tui":
		allowNew := false
		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "--new":
				allowNew = true
			case "--mode":
				if i+1 < len(args) {
					cfg.DefaultMode = args[i+1]
					i++
				}
			}
		}
		return runTUI(ctx, provider, cfg, allowNew)
	case "snip":
		return runSnip(ctx, provider, args[1:], out)
	case "clean", "-n", "--digits":
		return runTransform(ctx, provider, cfg, "digits-only", out)
	case "apply":
		if len(args) < 2 || args[1] == "" {
			return fmt.Errorf("請指定轉換器 ID，例如：clipbin apply digits-only")
		}
		return runTransform(ctx, provider, cfg, args[1], out)
	case "save":
		return runSaveImage(ctx, provider, args[1:], out)
	case "daemon":
		return runDaemon(ctx, args[1:], provider, cfg, out)
	case "help", "-h", "--help":
		printHelp(out)
		return nil
	default:
		return fmt.Errorf("未知的指令 %q（執行 cliptonum help 查看用法）", args[0])
	}
}

func loadConfigOrDefault() config.Config {
	cfgPath, err := config.DefaultPath()
	if err != nil {
		return config.Default()
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return config.Default()
	}
	return cfg
}

func loadSnippetsOrDefault() (snippets.Store, string) {
	snipPath, err := snippets.DefaultPath()
	if err != nil {
		return snippets.Default(), ""
	}
	st, err := snippets.Load(snipPath)
	if err != nil {
		return snippets.Default(), snipPath
	}
	return st, snipPath
}

func buildRegistry(cfg config.Config) *transform.Registry {
	reg := transform.NewDefaultRegistry()
	_ = cfg.ApplyToRegistry(reg)
	return reg
}

func openDefaultStore() *storage.Store {
	dbPath, err := storage.DefaultDBPath()
	if err != nil {
		return nil
	}
	st, err := storage.Open(dbPath)
	if err != nil {
		return nil
	}
	return st
}

func runTUI(ctx context.Context, provider clipboard.Provider, cfg config.Config, allowNew bool) error {
	var progPtr atomic.Pointer[tea.Program]
	if !allowNew {
		guard, focused, err := instance.TryFocusOrAcquire("", func() {
			if p := progPtr.Load(); p != nil {
				p.Send(tui.ExternalFocusMsg{})
			}
		})
		if err == nil && focused {
			return nil
		}
		if guard != nil {
			defer guard.Close()
		}
	}

	store := openDefaultStore()
	if store != nil {
		defer store.Close()
	}

	cacheDir, _ := storage.DefaultImageCacheDir()
	configPath, _ := config.DefaultPath()
	snipStore, snipPath := loadSnippetsOrDefault()
	model := tui.NewModelWithOptions(ctx, provider, buildRegistry(cfg), store, tui.Options{
		QuitOnEnter:        cfg.QuitOnEnter,
		MaxHistoryItems:    cfg.MaxHistoryItems,
		DefaultMode:        cfg.DefaultMode,
		DefaultTransformer: cfg.DefaultTransformer,
		ImageCacheDir:      cacheDir,
		Config:             cfg,
		ConfigPath:         configPath,
		Snippets:           &snipStore,
		SnippetsPath:       snipPath,
	})
	prog := tea.NewProgram(model, tea.WithAltScreen())
	progPtr.Store(prog)
	_, err := prog.Run()
	return err
}

func runDaemon(ctx context.Context, args []string, provider clipboard.Provider, cfg config.Config, out io.Writer) error {
	pidPath, err := daemon.DefaultPIDPath()
	if err != nil {
		return err
	}

	if len(args) > 0 && args[0] == "status" {
		if pid, err := daemon.ReadPID(pidPath); err == nil {
			_, _ = fmt.Fprintf(out, "cliptonum daemon PID: %d (PID 檔: %s)\n", pid, pidPath)
		} else {
			_, _ = fmt.Fprintln(out, "cliptonum daemon 目前未在執行中。")
		}
		return nil
	}

	dbPath, err := storage.DefaultDBPath()
	if err != nil {
		return err
	}
	st, err := storage.Open(dbPath)
	if err != nil {
		return fmt.Errorf("開啟歷史資料庫失敗: %w", err)
	}
	defer st.Close()

	if err := daemon.WritePID(pidPath); err == nil {
		defer daemon.RemovePID(pidPath)
	}

	cacheDir, _ := storage.DefaultImageCacheDir()
	var ttl time.Duration
	if cfg.HistoryTTLDays > 0 {
		ttl = time.Duration(cfg.HistoryTTLDays) * 24 * time.Hour
	}

	sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	_, _ = fmt.Fprintf(out, "cliptonum daemon 已啟動（後端: %s，資料庫: %s）\n", provider.Name(), dbPath)
	d := daemon.New(provider, st, daemon.Options{
		MaxItems:       cfg.MaxHistoryItems,
		TTL:            ttl,
		IgnoreKeywords: cfg.IgnoreKeywords,
		ImageCacheDir:  cacheDir,
	})
	return d.Run(sigCtx)
}

func runTransform(ctx context.Context, provider clipboard.Provider, cfg config.Config, transformerID string, out io.Writer) error {
	reg := buildRegistry(cfg)
	tr, ok := reg.Get(transformerID)
	if !ok {
		return fmt.Errorf("找不到轉換器 %q", transformerID)
	}

	original, err := provider.ReadText(ctx)
	if err != nil {
		if errors.Is(err, clipboard.ErrEmpty) {
			_, _ = fmt.Fprintln(out, "剪貼簿中沒有文字內容。")
			return nil
		}
		return fmt.Errorf("讀取剪貼簿失敗: %w", err)
	}

	cleaned, err := tr.Transform(original)
	if err != nil {
		return fmt.Errorf("轉換失敗: %w", err)
	}

	if err := provider.WriteText(ctx, cleaned); err != nil {
		return fmt.Errorf("寫入剪貼簿失敗: %w", err)
	}

	_, _ = fmt.Fprintf(out, "轉換器：%s (%s)\n", tr.Name(), tr.ID())
	_, _ = fmt.Fprintf(out, "原始字串：%s\n", original)
	_, _ = fmt.Fprintf(out, "處理後字串：%s\n", cleaned)
	_, _ = fmt.Fprintln(out, "已將處理後的字串寫回剪貼簿。")
	return nil
}

func runSaveImage(ctx context.Context, provider clipboard.Provider, args []string, out io.Writer) error {
	pngData, err := provider.ReadImage(ctx)
	if err != nil {
		if errors.Is(err, clipboard.ErrEmpty) {
			_, _ = fmt.Fprintln(out, "剪貼簿中沒有圖片內容。")
			return nil
		}
		return fmt.Errorf("讀取剪貼簿圖片失敗: %w", err)
	}

	targetPath := fmt.Sprintf("clipbin_%s.png", time.Now().Format("20060102_150405"))
	if len(args) > 0 && args[0] != "" {
		targetPath = args[0]
	}

	if err := storage.SaveImageFile(targetPath, pngData); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "已將剪貼簿圖片儲存至：%s（%d bytes）\n", targetPath, len(pngData))
	return nil
}

func runSnip(ctx context.Context, provider clipboard.Provider, args []string, out io.Writer) error {
	st, _ := loadSnippetsOrDefault()
	if len(args) == 0 || args[0] == "list" {
		groupFilter := ""
		if len(args) > 1 {
			groupFilter = args[1]
		}
		for _, g := range st.Groups {
			if groupFilter != "" && !equalFold(g.ID, groupFilter) && !equalFold(g.Name, groupFilter) {
				continue
			}
			_, _ = fmt.Fprintf(out, "[%s] %s\n", g.ID, g.Name)
			for i, item := range g.Items {
				shortcut := item.Shortcut
				if shortcut == "" {
					shortcut = item.ID
				}
				_, _ = fmt.Fprintf(out, "  %d. [%s] %s\n", i+1, shortcut, item.Title)
			}
		}
		return nil
	}

	stdoutOnly := false
	key := ""
	for _, a := range args {
		if a == "--stdout" {
			stdoutOnly = true
		} else if key == "" {
			key = a
		}
	}
	if key == "" {
		return fmt.Errorf("請指定片段短碼或 ID，例如：clipbin snip ubn")
	}

	g, item, ok := st.FindByKey(key)
	if !ok {
		return fmt.Errorf("找不到常用片段 %q（執行 clipbin snip list 查看可用片段）", key)
	}
	if stdoutOnly {
		_, _ = fmt.Fprint(out, item.Content)
		return nil
	}
	if err := provider.WriteText(ctx, item.Content); err != nil {
		return fmt.Errorf("寫入剪貼簿失敗: %w", err)
	}
	_, _ = fmt.Fprintf(out, "已複製常用片段：[%s] %s\n", g.Name, item.Title)
	return nil
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

func printHelp(out io.Writer) {
	_, _ = fmt.Fprintln(out, `cliptonum - 跨平台 TUI 剪貼簿轉換與管理工具

用法:
  cliptonum                     直接啟動互動式 TUI 介面（若已開啟則喚醒至前景）
  cliptonum --new               強制開啟新的 TUI 視窗
  cliptonum --mode <mode>       指定啟動分頁（history / snippets / transform）
  cliptonum snip <key>          將指定短碼或 ID 的常用片段寫入剪貼簿（可加 --stdout）
  cliptonum snip list [group]   列出所有或指定群組的常用片段
  cliptonum apply <id>          以指定轉換器直接處理剪貼簿內容並寫回
  cliptonum clean | -n          快速移除剪貼簿中的非數字字元並寫回
  cliptonum save [path]         將剪貼簿中的圖片儲存為檔案（支援 .png / .jpg）
  cliptonum daemon              於目前終端機啟動剪貼簿歷史監聽
  cliptonum daemon status       查看監聽程式 PID 狀態
  cliptonum help                顯示此說明訊息`)
}
