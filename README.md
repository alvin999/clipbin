# 🥞 clipbin（可立秉）

[![Version](https://img.shields.io/badge/Version-v0.1.0-orange.svg)](./CHANGELOG.md)
[![Go Version](https://img.shields.io/badge/Go-1.27.4%2B-blue?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Platform-Windows%20%7C%20macOS%20%7C%20Linux-lightgrey.svg)](#)
[![Made with Go](https://img.shields.io/badge/Made%20with-Go-00ADD8?logo=go&logoColor=white)](https://go.dev/)

**clipbin（可立秉）** 是一款跨平台、高效能的 **TUI 剪貼簿管理與轉換工具**——結合 **剪貼簿（Clip）＋ 暫存籃（Bin）** 的功能意象，並取中文「可麗餅」的諧音記憶點，幫你把日常複製的文字與圖片整齊收進暫存籃。直接執行即可進入雙欄互動介面，提供即時文字轉換預覽、自由編輯與串接轉換、模糊搜尋、持久化歷史紀錄、終端機圖片視覺預覽與背景監聽功能，同時保留極速的 CLI 淨化與轉換模式。

---

## ✨ 主要特色

- 🖥️ **直接啟動 TUI 與單一實例喚醒**：無參數執行 `clipbin` 立即進入全螢幕雙欄互動介面（基於 Bubble Tea）；若視窗已開啟則自動喚醒至前景並重讀剪貼簿（可使用 `--new` 強制多開）
- 🔄 **可擴充文字轉換管線與串接編輯**：
  - 內建純數字淨化（`digits-only`）、空白修剪、單行壓縮、JSON 美化/壓縮、URL / Base64 編解碼、大小寫與 `snake_case`、移除 ANSI 色碼
  - 支援自由文字編輯模式（`e`）與轉換結果串接（`Space`），並可在 `config.toml` 自訂正規表示式轉換規則
- 🖼️ **終端機圖片快取與視覺化預覽**：
  - 自動快取剪貼簿圖片，支援原生終端機圖片協定（Sixel、iTerm2、Kitty）及 Half-block / ASCII 降級預覽
  - 支援全螢幕放大（`z`）、捲動預覽（`PgUp`/`PgDn`）、以系統預設檢視器開啟原圖（`o`），以及匯出為 `.png` / `.jpg`（`w` 或 `clipbin save`）
- 🕘 **背景常駐與持久化歷史**：
  - `clipbin daemon` 背景自動收集剪貼簿變動（內建 SHA-256 去重、防抖與敏感關鍵字過濾）
  - 採用純 Go 嵌入式資料庫 `bbolt`，支援釘選（`★`）、分類篩選（全部/釘選/文字/圖片）、編號快速複製（`1`–`9`）、搜尋與刪除
- 🌍 **全作業系統支援**：
  - **Windows**：原生 Win32 API（無 CGO 依賴），支援 TUI 內建全域快速鍵設定精靈（`s`）
  - **macOS**：原生 Cocoa Pasteboard（並支援 `pbcopy`/`pbpaste` 純 Go 交叉編譯備援）
  - **Linux / WSL**：自動偵測 Wayland（`wl-clipboard`）、X11（原生 / `xclip` / `xsel`）與 WSL（`clip.exe` / `powershell.exe`）
- ⚡ **保留 CLI 相容模式**：`clipbin clean`（或 `-n`）一鍵淨化純數字寫回剪貼簿，並支援 `clipbin apply <id>` 直接套用任意轉換器

---

## 🚀 快速開始

### 📥 下載與安裝

#### 方式一：下載預編譯執行檔（推薦）

請前往 [GitHub Releases](https://github.com/alvin999/cliptonum/releases) 頁面下載對應作業系統與 CPU 架構的壓縮檔，解壓縮後即可直接使用（無需安裝 Go 環境，無 CGO 依賴）：

- **Windows**：下載 `clipbin_<version>_windows_amd64.zip`（或 `arm64.zip`），解壓後取得 `clipbin.exe`。
- **macOS**：下載 `clipbin_<version>_darwin_arm64.tar.gz`（Apple Silicon）或 `darwin_amd64.tar.gz`（Intel），解壓後執行：
  ```bash
  tar -xzf clipbin_*_darwin_*.tar.gz
  chmod +x clipbin
  sudo mv clipbin /usr/local/bin/
  ```
- **Linux / WSL**：
  - **AppImage（免解壓直接執行）**：下載 `clipbin_<version>_linux_x86_64.AppImage`（或 `aarch64.AppImage`），賦予執行權限即可使用：
    ```bash
    chmod +x clipbin_*_linux_*.AppImage
    ./clipbin_*_linux_*.AppImage
    ```
  - **壓縮檔（`.tar.gz`）**：下載 `clipbin_<version>_linux_amd64.tar.gz`（或 `arm64.tar.gz`），解壓後執行：
    ```bash
    tar -xzf clipbin_*_linux_*.tar.gz
    chmod +x clipbin
    sudo mv clipbin /usr/local/bin/
    ```
  > 💡 Linux 桌面環境建議安裝 `wl-clipboard`（Wayland）或 `xclip` / `xsel`（X11）以獲得最佳剪貼簿支援。

#### 方式二：透過 Go 安裝

需 Go 1.27.4 或更新版本：

```bash
go install github.com/alvin999/clipbin@latest
```

### 直接啟動 TUI

```bash
clipbin
```

### 常用 TUI 快捷鍵

| 快捷鍵 | 說明 |
| :--- | :--- |
| `Tab` | 在「剪貼簿歷史」與「編輯／轉換器」間切換（帶入選中文字） |
| `↑` / `k`、`↓` / `j` | 上下移動選取 |
| `/` | 即時模糊搜尋歷史內容或轉換器（`Enter` 確認，`Esc` 清除） |
| `Enter` | 套用／複製選中項目（預設保留畫面，可於 `config.toml` 設 `quit_on_enter = true`） |
| `y` | 套用／複製選中項目並保留介面 |
| `Q` | 套用／複製選中項目並退出 |
| `1`–`9` | （剪貼簿）快速複製對應編號項目 |
| `f` | （剪貼簿）循環切換篩選（全部 / 釘選 / 文字 / 圖片） |
| `w` | （剪貼簿）將選中圖片另存為檔案（`.png` / `.jpg`） |
| `v` | （剪貼簿）切換圖片視覺預覽 / 純資訊檢視 |
| `m` | （剪貼簿）循環切換圖片渲染模式（`sixel` / `iterm2` / `kitty` / `halfblock` / `ascii`） |
| `z` | （剪貼簿）切換全螢幕放大圖片預覽 |
| `o` | （剪貼簿）以系統預設圖片檢視器開啟原圖 |
| `PgUp` / `PgDn` | 捲動右側預覽內容 |
| `t` | （剪貼簿）將選中文字項目載入編輯／轉換器 |
| `p` | （剪貼簿）釘選 / 取消釘選 |
| `d` / `D` | （剪貼簿）刪除單筆 / 清空未釘選紀錄 |
| `e` | （編輯／轉換）進入自由文字編輯模式（`Ctrl+S` 儲存） |
| `Space` | （編輯／轉換）將預覽結果設為新編輯基準（串接轉換） |
| `r` | 重新讀取系統剪貼簿 |
| `s` | 設定全域快速鍵（免背景常駐） |
| `c` | 開啟偏好設定介面（直接修改並寫入 `config.toml`） |
| `?` | 顯示 / 隱藏快捷鍵說明 |
| `q` / `Esc` | 退出 |

### CLI 子指令

```bash
clipbin                    # 直接啟動 TUI（若已開啟則喚醒至前景）
clipbin --new              # 強制開啟新的 TUI 視窗
clipbin apply <id>         # 以指定轉換器直接處理剪貼簿內容並寫回
clipbin clean              # 立即移除剪貼簿中的非數字字元（同 -n / --digits）
clipbin save [path]        # 將剪貼簿中的圖片儲存為檔案（支援 .png / .jpg）
clipbin daemon             # 於終端機前景啟動剪貼簿歷史監聽
clipbin daemon status      # 查看監聽程式 PID 狀態
clipbin help               # 顯示用法說明
```

### ⌨️ Windows 快速鍵一鍵開啟（免背景常駐）

1. 對編譯好的 `clipbin.exe` 按右鍵 → **「建立捷徑」**（建議放於桌面或開始功能表）。
2. 對該捷徑按右鍵 → **「內容」** → 在 **「快速鍵(K)」** 欄位按下您偏好的組合鍵（例如 `Ctrl + Alt + V`）→ 確定即可。
3. 平時不佔用任何背景資源；需要時按下快速鍵即開啟 TUI，**若視窗已經開啟則會自動喚醒到前景並重讀剪貼簿**（如需強制多開可加上 `--new`），開著視窗期間會自動即時收集複製歷史，按 `Enter` 複製不會關閉視窗，按 `q` 或 `Esc` 關閉。
4. 亦可在 TUI 內直接按下 `s` 開啟「全域快速鍵設定精靈」一鍵建立或移除捷徑。

---

## ⚙️ 設定檔 (`config.toml`)

> 💡 **免手寫設定**：直接於 TUI 中按下 `c` 即可開啟「偏好設定」介面，調整預設啟動畫面、預設轉換器、Enter 行為、歷史上限、保留天數與忽略關鍵字，並自動儲存至 `config.toml`（未建立設定檔時亦會使用內建預設值）。若需新增 `[[custom_transformers]]` 自訂正規表示式轉換規則，可再手動編輯以下設定檔。

設定檔位於作業系統標準設定目錄下的 `clipbin/config.toml`（例如 Windows `%AppData%\clipbin\config.toml`、macOS `~/Library/Application Support/clipbin/config.toml`、Linux `~/.config/clipbin/config.toml`）：

```toml
max_history_items = 200
history_ttl_days = 30
default_mode = "history"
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
go build -o clipbin .
```

交叉編譯範例（無 CGO）：

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o bin/clipbin_windows_amd64.exe .
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -o bin/clipbin_darwin_arm64 .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o bin/clipbin_linux_amd64 .
```

---

## 📋 更新紀錄

完整版本異動與新增功能請參閱 [CHANGELOG.md](./CHANGELOG.md) 或 [GitHub Releases](https://github.com/alvin999/cliptonum/releases)。

---

Made with ❤️ in Go
