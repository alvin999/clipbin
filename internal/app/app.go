package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/alvin999/cliptonum/internal/clipboard"
	"github.com/alvin999/cliptonum/internal/config"
	"github.com/alvin999/cliptonum/internal/daemon"
	"github.com/alvin999/cliptonum/internal/service"
	"github.com/alvin999/cliptonum/internal/storage"
	"github.com/alvin999/cliptonum/internal/transform"
	"github.com/alvin999/cliptonum/internal/tray"
	"github.com/alvin999/cliptonum/internal/tui"
	tea "github.com/charmbracelet/bubbletea"
)

// Run dispatches CLI subcommands or launches the interactive TUI when no arguments are given.
func Run(ctx context.Context, args []string, provider clipboard.Provider, out io.Writer) error {
	if provider == nil {
		return clipboard.ErrUnavailable
	}

	cfg := loadConfigOrDefault()

	if len(args) == 0 {
		return runTUI(ctx, provider, cfg)
	}

	switch args[0] {
	case "tui":
		return runTUI(ctx, provider, cfg)
	case "clean", "-n", "--digits":
		return runClean(ctx, provider, cfg, out)
	case "daemon":
		return runDaemon(ctx, args[1:], provider, cfg, out)
	case "tray":
		return runTray(ctx, provider, cfg)
	case "service":
		return runService(args[1:], out)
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

func runTUI(ctx context.Context, provider clipboard.Provider, cfg config.Config) error {
	store := openDefaultStore()
	if store != nil {
		defer store.Close()
	}

	model := tui.NewModelWithOptions(ctx, provider, buildRegistry(cfg), store, tui.Options{
		QuitOnEnter:        cfg.QuitOnEnter,
		MaxHistoryItems:    cfg.MaxHistoryItems,
		DefaultTransformer: cfg.DefaultTransformer,
	})
	prog := tea.NewProgram(model, tea.WithAltScreen())
	_, err := prog.Run()
	return err
}

func runService(args []string, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("請指定子指令：cliptonum service install | uninstall | status")
	}

	switch args[0] {
	case "install":
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("取得執行檔路徑失敗: %w", err)
		}
		info, err := service.Install(exe)
		if err != nil {
			return fmt.Errorf("安裝開機背景服務失敗: %w", err)
		}
		_, _ = fmt.Fprintf(out, "已安裝背景服務 (%s): %s\n", info.Platform, info.Path)
		return nil
	case "uninstall":
		info, err := service.Uninstall()
		if err != nil {
			return fmt.Errorf("移除開機背景服務失敗: %w", err)
		}
		_, _ = fmt.Fprintf(out, "已移除背景服務 (%s): %s\n", info.Platform, info.Path)
		return nil
	case "status":
		info, err := service.Status()
		if err != nil {
			return fmt.Errorf("查詢背景服務狀態失敗: %w", err)
		}
		if info.Installed {
			_, _ = fmt.Fprintf(out, "開機背景服務已安裝 (%s): %s\n", info.Platform, info.Path)
		} else {
			_, _ = fmt.Fprintf(out, "開機背景服務尚未安裝 (%s): %s\n", info.Platform, info.Path)
		}
		return nil
	default:
		return fmt.Errorf("未知的 service 子指令 %q（可用: install, uninstall, status）", args[0])
	}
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

func runTray(ctx context.Context, provider clipboard.Provider, cfg config.Config) error {
	trayCtx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// Run background clipboard history recorder alongside the tray icon if DB opens cleanly.
	if dbPath, err := storage.DefaultDBPath(); err == nil {
		if st, err := storage.Open(dbPath); err == nil {
			defer st.Close()
			cacheDir, _ := storage.DefaultImageCacheDir()
			var ttl time.Duration
			if cfg.HistoryTTLDays > 0 {
				ttl = time.Duration(cfg.HistoryTTLDays) * 24 * time.Hour
			}
			d := daemon.New(provider, st, daemon.Options{
				MaxItems:       cfg.MaxHistoryItems,
				TTL:            ttl,
				IgnoreKeywords: cfg.IgnoreKeywords,
				ImageCacheDir:  cacheDir,
			})
			go func() {
				_ = d.Run(trayCtx)
			}()
		}
	}

	exePath, _ := os.Executable()
	_, wtErr := exec.LookPath("wt.exe")
	hasWT := wtErr == nil

	return tray.Run(trayCtx, tray.Options{
		Tooltip: "cliptonum - 剪貼簿管理與轉換",
		Callbacks: tray.Callbacks{
			OnOpenTUI: func() {
				if exePath == "" {
					return
				}
				name, cmdArgs := tray.LaunchTerminalCommand(exePath, hasWT)
				_ = exec.Command(name, cmdArgs...).Start()
			},
			OnClean: func() {
				_ = runClean(trayCtx, provider, cfg, io.Discard)
			},
			OnExit: func() {
				cancel()
			},
		},
	})
}

func runClean(ctx context.Context, provider clipboard.Provider, cfg config.Config, out io.Writer) error {
	original, err := provider.ReadText(ctx)
	if err != nil {
		if errors.Is(err, clipboard.ErrEmpty) {
			_, _ = fmt.Fprintln(out, "剪貼簿中沒有文字內容。")
			return nil
		}
		return fmt.Errorf("讀取剪貼簿失敗: %w", err)
	}

	reg := buildRegistry(cfg)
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
  cliptonum                 直接啟動互動式 TUI 介面
  cliptonum tray            啟動系統匣常駐圖示並於背景記錄歷史 (Windows)
  cliptonum daemon          啟動背景剪貼簿歷史監聽常駐程式
  cliptonum daemon status   查看常駐程式 PID 狀態
  cliptonum service install 安裝開機自動背景常駐服務 (支援 uninstall / status)
  cliptonum clean | -n      快速移除剪貼簿中的非數字字元並寫回
  cliptonum help            顯示此說明訊息`)
}
