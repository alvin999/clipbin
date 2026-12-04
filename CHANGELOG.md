# 更新紀錄 / Changelog

本文件記錄 **clipbin（可立秉）** 各版本的重要變更與新增功能，格式參考 [Keep a Changelog](https://keepachangelog.com/zh-TW/1.1.0/)。  
This file documents notable changes and new features for **clipbin**, following [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

---

## [v0.1.1] - 2026-12-03

### ✨ 新增功能（繁體中文）
- **常用片段群組（Snippets / 進階釘選分頁）**：
  - 新增獨立「`2. 常用片段`」分頁（`Tab` 於剪貼簿、常用片段、編輯／轉換間循環切換），可於 `config.toml` 或偏好設定（`c`）將 `default_mode` 設為 `snippets`。
  - 支援依群組分類管理高頻文字（如 Email、公司統編、地址、匯款資訊、罐頭回覆），以 `←` / `→`（或 `h` / `l`）切換群組，並以自動換行群組標籤列完整顯示各群組與筆數。
  - 每個群組皆有獨立且穩定的 `1`–`9` 編號槽位，按 `1`–`9` 或 `Enter` 即可快速寫入系統剪貼簿。
- **全分頁通用快速短碼觸發鍵（`:`）**：
  - 於任意分頁按下 `:` 即可開啟底部短碼輸入列，輸入完整短碼或 ID（如 `ubn`、`mail`）並按 `Enter` 直接複製對應片段，無須切換分頁。
- **TUI 內建常用片段與群組管理**：
  - 常用片段頁支援 `a` 新增、`e` 編輯（支援多行內容與短碼/標籤）、`d` 刪除、`[` / `]` 上下調整 `1`–`9` 排序順位、`M` 管理群組（新增／重新命名／刪除）、`t` 送入編輯／轉換器，以及 `r` 重新載入。
  - 剪貼簿歷史頁支援按 `S` 將選中文字項目一鍵另存為常用片段。
- **獨立儲存與 CLI 指令擴充**：
  - 常用片段獨立儲存於設定目錄下的 `snippets.toml`（與 `history.db`、`config.toml` 分離）。
  - 新增 `clipbin --mode <history|snippets|transform>` 指定啟動分頁，以及 `clipbin snip <key>`（支援 `--stdout`）與 `clipbin snip list [group]` 子指令。

### ✨ New Features (English)
- **Snippets Tab (Grouped Quick-Access Pinboard)**:
  - Added a dedicated `2. Snippets` tab (`Tab` cycles through History, Snippets, and Transform), configurable via `default_mode = "snippets"`.
  - Organize frequently used text (Email, Tax ID, Address, Bank Info, Canned Replies) into groups with wrapped group tabs (`←` / `→` or `h` / `l` to switch) and stable per-group `1`–`9` quick-copy slots.
- **Global Quick-Snippet Prompt (`:`)**:
  - Press `:` from any tab to enter an exact snippet shortcut or ID and copy it to the clipboard on `Enter` without switching tabs.
- **In-TUI Snippet & Group Management**:
  - Added `a` (new), `e` (edit multiline content/shortcut/tags), `d` (delete), `[` / `]` (reorder `1`–`9` slots), `M` (manage groups), `t` (send to transformer), and `r` (reload) in Snippets mode, plus `S` in History mode to save text entries directly as snippets.
- **Standalone Storage & CLI Subcommands**:
  - Persists snippets in `snippets.toml` alongside `config.toml`, isolated from `history.db`.
  - Added `clipbin --mode <history|snippets|transform>`, `clipbin snip <key>` (with `--stdout`), and `clipbin snip list [group]`.

---

## [v0.1.0] - 2026-12-03

### 📥 下載與安裝 / Download & Installation

請從下方的 **Assets** 下載對應作業系統與架構的壓縮檔，解壓後即可直接執行（純 Go 編譯、無 CGO 依賴）：  
Download the archive matching your OS and architecture from **Assets** below, extract it, and run directly (pure Go binary, no CGO required):

| 作業系統 / OS | 架構 / Arch | 檔案名稱 / Archive |
| :--- | :--- | :--- |
| Windows | x86_64 (64-bit) | `clipbin_0.1.0_windows_amd64.zip` |
| Windows | ARM64 | `clipbin_0.1.0_windows_arm64.zip` |
| macOS | Apple Silicon (M1–M4) | `clipbin_0.1.0_darwin_arm64.tar.gz` |
| macOS | Intel | `clipbin_0.1.0_darwin_amd64.tar.gz` |
| Linux (AppImage) | x86_64 (64-bit) | `clipbin_0.1.0_linux_x86_64.AppImage` |
| Linux (AppImage) | ARM64 (aarch64) | `clipbin_0.1.0_linux_aarch64.AppImage` |
| Linux (tar.gz) | x86_64 (64-bit) | `clipbin_0.1.0_linux_amd64.tar.gz` |
| Linux (tar.gz) | ARM64 | `clipbin_0.1.0_linux_arm64.tar.gz` |

> **Linux AppImage 快速執行範例：**
> ```bash
> chmod +x clipbin_0.1.0_linux_x86_64.AppImage
> ./clipbin_0.1.0_linux_x86_64.AppImage
> ```
>
> **Linux / macOS `.tar.gz` 安裝範例：**
> ```bash
> tar -xzf clipbin_0.1.0_linux_amd64.tar.gz
> chmod +x clipbin
> sudo mv clipbin /usr/local/bin/
> ```

---

### ✨ 新增功能（繁體中文）
- **專案重塑與跨平台架構**：正式定名為 **clipbin（可立秉）**，支援 Windows、macOS、Linux / WSL 純 Go 無 CGO 編譯與執行。
- **單一實例與跨平台視窗喚醒**：重複啟動 `clipbin` 時透過本機 IPC 自動喚醒已開啟的視窗並重讀剪貼簿（支援 Windows、macOS、Linux），並新增 `--new` 旗標允許強制多開。
- **終端機圖片視覺化預覽**：支援原生終端機圖片協定（Sixel、iTerm2、Kitty）及 Half-block / ASCII 降級預覽；支援切換預覽（`v`）、切換渲染模式（`m`）、全螢幕放大（`z`）、以系統預設圖片檢視器開啟原圖（`o`）以及捲動預覽（`PgUp`/`PgDn`）。
- **圖片快取、匯出與存檔指令**：支援剪貼簿圖片自動快取與回寫，TUI 內按 `w` 可將圖片另存為 `.png` / `.jpg`，並新增 `clipbin save [path]` CLI 子指令。
- **互動式 TUI 操作體驗強化**：
  - 預設開啟「剪貼簿歷史」視圖（可透過 `default_mode` 設定），按 `Tab` 切換至「編輯／轉換器」並帶入選中文字。
  - 新增 `e` 進入自由文字編輯模式（`Ctrl+S` 儲存）與 `Space` 串接轉換（將預覽結果設為新編輯基準）。
  - 新增 `1`–`9` 快速複製對應編號項目，以及 `f` 循環切換歷史篩選（全部 / 釘選 / 文字 / 圖片）。
- **全域快速鍵精靈與 `apply` 子指令**：TUI 內按 `s` 開啟快速鍵設定精靈（免背景常駐一鍵啟動或套用轉換），並新增 `clipbin apply <id>` 直接執行指定轉換器。
- **TUI 內建偏好設定介面**：TUI 內按 `c` 可直接調整預設模式、預設轉換器、Enter 行為、歷史上限、保留天數與忽略關鍵字，並自動寫回 `config.toml`。
- **持久化歷史與自訂規則**：整合 `bbolt` 嵌入式資料庫（支援釘選、搜尋、TTL 與敏感關鍵字過濾）與 `config.toml` 自訂正規表示式轉換規則。

### ✨ New Features (English)
- **Rebrand & Cross-Platform Architecture**: Officially renamed to **clipbin**, supporting pure-Go, CGO-free builds across Windows, macOS, and Linux / WSL (including Linux AppImage).
- **Single-Instance Lock & Window Wakeup**: Launching `clipbin` while an instance is already running automatically focuses the existing window and reloads the clipboard via local IPC (Windows, macOS, Linux); pass `--new` to force a new window.
- **Visual Terminal Image Preview**: Supports native terminal image protocols (Sixel, iTerm2, Kitty) with Half-block and ASCII fallbacks; toggle preview (`v`), cycle render mode (`m`), fullscreen zoom (`z`), open in system viewer (`o`), and scroll (`PgUp`/`PgDn`).
- **Image Caching, Export & CLI Save**: Automatically caches clipboard images; press `w` in TUI to export as `.png` / `.jpg`, or use the new `clipbin save [path]` CLI command.
- **Enhanced Interactive TUI Workflow**:
  - Starts in Clipboard History view by default (configurable via `default_mode`); press `Tab` to load the selected text into the Editor/Transformer view.
  - Added free-text editing mode (`e`, save with `Ctrl+S`) and transform chaining (`Space` to promote the preview result as the new input).
  - Added `1`–`9` quick copy by index and `f` to cycle history filters (All / Pinned / Text / Image).
- **Global Shortcut Wizard & `apply` Subcommand**: Press `s` in TUI to configure global shortcuts without a background daemon, and use `clipbin apply <id>` to run any transformer directly from CLI.
- **In-TUI Settings Editor**: Press `c` in TUI to interactively configure preferences (default mode, default transformer, Enter behavior, history limits, TTL, ignored keywords) and save directly to `config.toml`.
- **Persistent History & Custom Rules**: Powered by `bbolt` embedded storage (with pinning, search, TTL, and sensitive keyword filtering) and custom regex rules in `config.toml`.
