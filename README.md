# 🧮 cliptonum

[![Go Version](https://img.shields.io/badge/Go-1.18%2B-blue?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows-lightgrey.svg)](#)
[![Build](https://img.shields.io/badge/Build-Passing-brightgreen.svg)](#)
[![Made with Go](https://img.shields.io/badge/Made%20with-Go-00ADD8?logo=go&logoColor=white)](https://go.dev/)

---

**cliptonum** 是一個簡單但高效的命令行工具（CLI），專門用於從系統剪貼簿內容中移除所有非數字字符（如標點符號、字母、空格等），並將純數字結果寫回剪貼簿。

> 這個工具最初使用 **Python** 開發,現已使用 **Go 語言** 重寫，以實現更快的執行速度與更簡單的跨平台部署。

---

## ✨ 主要功能

- 🧹 **淨化剪貼簿**：一鍵清除剪貼簿中所有非數字字符  
- ⚡ **高效率**：採用 Go 語言編譯，啟動與執行速度極快  
- 💻 **跨平台支援**：支援 macOS 與 Windows 系統  
- 🔢 **保留內容**：僅保留 0–9 的數字  

---

## 🚀 使用方式

### 1️⃣ 下載執行檔（推薦）

從 [**Releases 頁面**](https://github.com/alvin999/cliptonum/releases) 下載對應您系統的執行檔,並放置於系統的 `$PATH` 路徑中（例如 `~/bin`）。

| 系統 | 檔案名稱 |
|------|-----------|
| 🪟 Windows 64-bit | `cliptonum_windows_amd64.exe` |
| 🍎 macOS (Intel) | `cliptonum_macos_amd64` |
| 🍏 macOS (Apple Silicon) | `cliptonum_macos_arm64` |

---

### 2️⃣ 執行步驟

1. 複製任意包含數字與雜亂字符的文字，例如：  
   ```
   訂單編號是：TW-456,789-A
   ```

2. 開啟終端機（或 Windows PowerShell / CMD）。

3. 執行程式：
   ```bash
   cliptonum
   ```

**範例輸出：**

```
原始字串：訂單編號是：TW-456,789-A
處理後字串：456789
已將處理後的字串寫回剪貼簿。
```

👉 現在貼上（Paste）內容，結果將是乾淨的：

```
456789
```

💡 **小提示：**  
若直接雙擊執行檔，程式會瞬間完成剪貼簿處理，但視窗可能立即關閉，因此建議從終端機執行以查看輸出。

---

## 🛠️ 開發與編譯 (Go Modules)

### 🔧 環境需求

需要安裝 Go 1.18 或更新版本。

### 📦 本地編譯

```bash
# 複製倉庫
git clone https://github.com/alvin999/cliptonum.git
cd cliptonum

# 初始化與同步模組
go mod tidy

# 編譯為單一平台執行檔
go build -o cliptonum .
```

### 🌍 交叉編譯多平台版本

| 目標平台 | 指令範例 |
|---------|---------|
| 🪟 Windows (AMD64) | `GOOS=windows GOARCH=amd64 go build -o bin/cliptonum_windows_amd64.exe .` |
| 🍎 macOS (Intel) | `GOOS=darwin GOARCH=amd64 go build -o bin/cliptonum_macos_amd64 .` |
| 🍏 macOS (Apple Silicon) | `GOOS=darwin GOARCH=arm64 go build -o bin/cliptonum_macos_arm64 .` |

---

## 🤝 貢獻與致謝

歡迎任何形式的貢獻！

如果您發現錯誤或有新功能建議，請提交 Pull Request 或開啟 Issue。

**特別感謝以下套件：**

- [golang.design/x/clipboard](https://golang.design/x/clipboard) — 讓跨平台剪貼簿操作變得簡單。

---

Made with ❤️ in Go
