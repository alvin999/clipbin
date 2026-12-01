# 背景常駐程式（Daemon）開機自啟指南

`cliptonum daemon` 可在背景持續監聽系統剪貼簿並自動紀錄文字與圖片歷史。以下為各作業系統的開機自動啟動設定方式。

---

## 🪟 Windows（工作排程器 / 啟動資料夾）

1. 按下 `Win + R`，輸入 `shell:startup` 開啟啟動資料夾。
2. 建立一個捷徑或 `.vbs` 靜默啟動腳本（`cliptonum-daemon.vbs`）：

```vbscript
Set WshShell = CreateObject("WScript.Shell")
WshShell.Run """C:\path\to\cliptonum.exe"" daemon", 0, False
```

---

## 🍎 macOS（launchd）

建立 `~/Library/LaunchAgents/com.alvin999.cliptonum.plist`：

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.alvin999.cliptonum</string>
  <key>ProgramArguments</key>
  <array>
    <string>/usr/local/bin/cliptonum</string>
    <string>daemon</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
</dict>
</plist>
```

載入服務：

```bash
launchctl load -w ~/Library/LaunchAgents/com.alvin999.cliptonum.plist
```

---

## 🐧 Linux（systemd --user）

建立 `~/.config/systemd/user/cliptonum.service`：

```ini
[Unit]
Description=cliptonum clipboard history daemon
After=graphical-session.target

[Service]
ExecStart=/usr/local/bin/cliptonum daemon
Restart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
```

啟用並啟動服務：

```bash
systemctl --user daemon-reload
systemctl --user enable --now cliptonum.service
```
