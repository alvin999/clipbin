# 🧮 cliptonum

[![Go Version](https://img.shields.io/badge/Go-1.27.4%2B-blue?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Platform-Windows%20%7C%20macOS%20%7C%20Linux-lightgrey.svg)](#)
[![Made with Go](https://img.shields.io/badge/Made%20with-Go-00ADD8?logo=go&logoColor=white)](https://go.dev/)

**cliptonum** 是一款跨平台、高效能的 **TUI 剪貼簿轉換與歷史管理工具**。直接執行即可進入雙欄互動介面，提供即時文字轉換預覽、模糊搜尋、持久化歷史紀錄、圖片快取與背景監聽功能，同時保留極速的 CLI 淨化模式。

---

## ✨ 主要特色

- 🖥️ **直接啟動 TUI**：無參數執行 `cliptonum` 立即進入全螢幕雙欄互動介面（基於 Bubble Tea）
- 🔄 **可擴充文字轉換管線**：
  - 內建純數字淨化（`digits-only`）、空白修剪、單行壓縮、JSON 美化/壓縮、URL / Base64 編解碼、大小寫與 `snake_case`、移除 ANSI 色碼
  - 支援在 `config.toml` 自訂正規表示式轉換規則
- 🕘 **背景常駐與持久化歷史**：
  - `cliptonum daemon` 背景自動收集剪貼簿變動（內建 SHA-256 去重、防抖與敏感關鍵字過濾）
  - 採用純 Go 嵌入式資料庫 `bbolt`，支援釘選（`★`）、搜尋、刪除與圖片快取回寫
- 🌍 **全作業系統支援**：
  - **Windows**：原生 Win32 API（無 CGO 依賴）
  - **macOS**：原生 Cocoa Pasteboard（並支援 `pbcopy`/`pbpaste` 純 Go 交叉編譯備援）
  - **Linux / WSL**：自動偵測 Wayland（`wl-clipboard`）、X11（原生 / `xclip` / `xsel`）與 WSL（`clip.exe` / `powershell.exe`）
- ⚡ **保留 CLI 相容模式**：`cliptonum clean`（或 `-n`）一鍵淨化純數字寫回剪貼簿

---

## 🚀 快速開始

### 直接啟動 TUI

```bash
cliptonum
```

### 常用 TUI 快捷鍵

| 快捷鍵 | 說明 |
| :--- | :--- |
| `Tab` | 切換「轉換器模式」與「歷史紀錄模式」 |
| `↑` / `k`、`↓` / `j` | 上下移動選取 |
| `/` | 即時模糊搜尋轉換器或歷史內容 |
| `Enter` | 套用／複製選中項目（預設保留畫面，可於 `config.toml` 設 `quit_on_enter = true`） |
| `Q` | 套用／複製選中項目並退出 |
| `y` | 套用／複製選中項目並保留介面 |
| `t` | （歷史模式）將選中歷史項目載入轉換器 |
| `p` | （歷史模式）釘選 / 取消釘選 |
| `d` / `D` | （歷史模式）刪除單筆 / 清空未釘選紀錄 |
| `r` | 重新讀取系統剪貼簿 |
| `?` | 顯示 / 隱藏快捷鍵說明 |
| `q` / `Esc` | 退出 |

### CLI 子指令

```bash
cliptonum clean              # 立即移除剪貼簿中的非數字字元（同 -n / --digits）
cliptonum tray               # 啟動 Windows 工具列系統匣常駐圖示（含背景歷史記錄）
cliptonum daemon             # 啟動背景歷史監聽常駐程式
cliptonum daemon status      # 查看背景常駐程式 PID 狀態
cliptonum service install    # 一鍵安裝開機背景常駐服務 (亦支援 uninstall / status)
cliptonum help               # 顯示用法說明
```

開機自動啟動背景服務設定請參考 [docs/autostart.md](docs/autostart.md)。

---

## ⚙️ 設定檔 (`config.toml`)

設定檔位於作業系統標準設定目錄下的 `cliptonum/config.toml`（例如 Windows `%AppData%\cliptonum\config.toml`、macOS `~/Library/Application Support/cliptonum/config.toml`、Linux `~/.config/cliptonum/config.toml`）：

```toml
max_history_items = 200
history_ttl_days = 30
default_transformer = "digits-only"
quit_on_enter = false
ignore_keywords = ["PASSWORD", "SECRET_TOKEN"]

[[custom_transformers]]
id = "strip-hyphens"
name = "移除連字號"
description = "移除所有 -"
pattern = "-"
replacement = ""
```

---

## 🛠️ 本地開發與多平台編譯

需求：Go 1.27.4 或更新版本。

```bash
go mod tidy
go test -v ./...
go build -o cliptonum .
```

交叉編譯範例（無 CGO）：

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o bin/cliptonum_windows_amd64.exe .
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -o bin/cliptonum_darwin_arm64 .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o bin/cliptonum_linux_amd64 .
```

---

Made with ❤️ in Go
