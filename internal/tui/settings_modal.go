package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/alvin999/clipbin/internal/config"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	settingsFieldDefaultMode = iota
	settingsFieldDefaultTransformer
	settingsFieldQuitOnEnter
	settingsFieldMaxHistory
	settingsFieldHistoryTTL
	settingsFieldIgnoreKeywords
	settingsFieldSave
	settingsFieldCount
)

func newSettingsInput() textinput.Model {
	ti := textinput.New()
	ti.CharLimit = 200
	ti.Width = 42
	return ti
}

func (m *Model) openSettingsModal() {
	m.showHelp = false
	m.showShortcut = false
	m.showSettings = true
	m.settingsCursor = 0
	m.settingsEditing = false
	m.settingsErr = nil
	m.settingsInput.Blur()

	draft := m.config
	if draft.MaxHistoryItems <= 0 {
		draft.MaxHistoryItems = m.maxHistoryItems
		if draft.MaxHistoryItems <= 0 {
			draft.MaxHistoryItems = 200
		}
	}
	if draft.DefaultMode == "" {
		draft.DefaultMode = "history"
	}
	if draft.DefaultTransformer == "" {
		draft.DefaultTransformer = "digits-only"
	}
	draft.QuitOnEnter = m.quitOnEnter
	m.settingsDraft = draft
}

func (m Model) handleSettingsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.settingsEditing {
		switch msg.String() {
		case "esc":
			m.settingsEditing = false
			m.settingsErr = nil
			m.settingsInput.Blur()
			return m, nil
		case "enter":
			return m.commitSettingsInput()
		}
		var cmd tea.Cmd
		m.settingsInput, cmd = m.settingsInput.Update(msg)
		return m, cmd
	}

	switch msg.String() {
	case "esc", "q":
		m.showSettings = false
		m.settingsErr = nil
		return m, m.syncImagePreviewCmd()
	case "ctrl+s":
		return m.saveSettings()
	case "up", "k":
		if m.settingsCursor > 0 {
			m.settingsCursor--
		}
		return m, nil
	case "down", "j":
		if m.settingsCursor < settingsFieldCount-1 {
			m.settingsCursor++
		}
		return m, nil
	case "left", "h":
		m.cycleSettingsOption(-1)
		return m, nil
	case "right", "l", " ":
		m.cycleSettingsOption(1)
		return m, nil
	case "enter":
		switch m.settingsCursor {
		case settingsFieldDefaultMode, settingsFieldDefaultTransformer, settingsFieldQuitOnEnter:
			m.cycleSettingsOption(1)
			return m, nil
		case settingsFieldMaxHistory:
			m.settingsEditing = true
			m.settingsErr = nil
			m.settingsInput.SetValue(strconv.Itoa(m.settingsDraft.MaxHistoryItems))
			m.settingsInput.CursorEnd()
			m.settingsInput.Focus()
			return m, textinput.Blink
		case settingsFieldHistoryTTL:
			m.settingsEditing = true
			m.settingsErr = nil
			m.settingsInput.SetValue(strconv.Itoa(m.settingsDraft.HistoryTTLDays))
			m.settingsInput.CursorEnd()
			m.settingsInput.Focus()
			return m, textinput.Blink
		case settingsFieldIgnoreKeywords:
			m.settingsEditing = true
			m.settingsErr = nil
			m.settingsInput.SetValue(strings.Join(m.settingsDraft.IgnoreKeywords, ", "))
			m.settingsInput.CursorEnd()
			m.settingsInput.Focus()
			return m, textinput.Blink
		case settingsFieldSave:
			return m.saveSettings()
		}
	}

	return m, nil
}

func (m *Model) cycleSettingsOption(delta int) {
	m.settingsErr = nil
	switch m.settingsCursor {
	case settingsFieldDefaultMode:
		modes := []string{"history", "transform", "snippets"}
		cur := strings.ToLower(strings.TrimSpace(m.settingsDraft.DefaultMode))
		idx := 0
		for i, mode := range modes {
			if mode == cur {
				idx = i
				break
			}
		}
		m.settingsDraft.DefaultMode = modes[(idx+delta+len(modes))%len(modes)]
	case settingsFieldQuitOnEnter:
		m.settingsDraft.QuitOnEnter = !m.settingsDraft.QuitOnEnter
	case settingsFieldDefaultTransformer:
		if m.registry == nil {
			return
		}
		all := m.registry.List()
		if len(all) == 0 {
			return
		}
		idx := 0
		for i, t := range all {
			if t.ID() == m.settingsDraft.DefaultTransformer {
				idx = i
				break
			}
		}
		next := (idx + delta + len(all)) % len(all)
		m.settingsDraft.DefaultTransformer = all[next].ID()
	}
}

func (m Model) commitSettingsInput() (tea.Model, tea.Cmd) {
	raw := strings.TrimSpace(m.settingsInput.Value())
	switch m.settingsCursor {
	case settingsFieldMaxHistory:
		val, err := strconv.Atoi(raw)
		if err != nil || val <= 0 {
			m.settingsErr = fmt.Errorf("歷史上限必須為大於 0 的整數")
			return m, nil
		}
		m.settingsDraft.MaxHistoryItems = val
	case settingsFieldHistoryTTL:
		val, err := strconv.Atoi(raw)
		if err != nil || val < 0 {
			m.settingsErr = fmt.Errorf("保留天數必須為 0（永久）或正整數")
			return m, nil
		}
		m.settingsDraft.HistoryTTLDays = val
	case settingsFieldIgnoreKeywords:
		parts := strings.Split(raw, ",")
		keywords := make([]string, 0, len(parts))
		for _, p := range parts {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				keywords = append(keywords, trimmed)
			}
		}
		m.settingsDraft.IgnoreKeywords = keywords
	}

	m.settingsEditing = false
	m.settingsErr = nil
	m.settingsInput.Blur()
	return m, nil
}

func (m Model) saveSettings() (tea.Model, tea.Cmd) {
	path := m.configPath
	if path == "" {
		var err error
		path, err = config.DefaultPath()
		if err != nil {
			m.settingsErr = err
			return m, nil
		}
	}

	if err := config.Save(path, m.settingsDraft); err != nil {
		m.settingsErr = err
		return m, nil
	}

	m.config = m.settingsDraft
	m.configPath = path
	m.quitOnEnter = m.settingsDraft.QuitOnEnter
	m.maxHistoryItems = m.settingsDraft.MaxHistoryItems
	m.showSettings = false
	m.settingsEditing = false
	m.settingsErr = nil
	m.statusMsg = fmt.Sprintf("已儲存設定至 %s", path)
	m.statusIsErr = false
	return m, m.syncImagePreviewCmd()
}

func (m Model) renderSettingsPanel(width, height int) string {
	pathDisplay := m.configPath
	if pathDisplay == "" {
		if p, err := config.DefaultPath(); err == nil {
			pathDisplay = p
		}
	}

	modeLabel := "history（剪貼簿歷史）"
	switch strings.ToLower(strings.TrimSpace(m.settingsDraft.DefaultMode)) {
	case "transform":
		modeLabel = "transform（編輯／轉換器）"
	case "snippets":
		modeLabel = "snippets（常用片段）"
	}
	quitLabel := "否（複製後保留視窗）"
	if m.settingsDraft.QuitOnEnter {
		quitLabel = "是（Enter 複製後立即退出）"
	}
	ttlLabel := fmt.Sprintf("%d 天", m.settingsDraft.HistoryTTLDays)
	if m.settingsDraft.HistoryTTLDays == 0 {
		ttlLabel = "0（永久保留）"
	}
	kwLabel := "（無）"
	if len(m.settingsDraft.IgnoreKeywords) > 0 {
		kwLabel = strings.Join(m.settingsDraft.IgnoreKeywords, ", ")
	}

	rows := []struct {
		label string
		value string
	}{
		{"預設啟動畫面", modeLabel + "  [←/→ 切換]"},
		{"預設轉換器", m.settingsDraft.DefaultTransformer + "  [←/→ 切換]"},
		{"Enter 複製後退出", quitLabel + "  [←/→ 切換]"},
		{"歷史紀錄上限", fmt.Sprintf("%d 筆  [Enter 編輯]", m.settingsDraft.MaxHistoryItems)},
		{"歷史保留天數", ttlLabel + "  [Enter 編輯]"},
		{"忽略敏感關鍵字", kwLabel + "  [Enter 編輯]"},
		{"", "💾 儲存設定並套用 (Enter / Ctrl+S)"},
	}

	lines := []string{
		sectionTitleStyle.Render("偏好設定 (config.toml)"),
	}
	if pathDisplay != "" {
		lines = append(lines, mutedStyle.Render("設定檔位置: "+pathDisplay))
	}
	lines = append(lines, "")

	for i, row := range rows {
		prefix := "  "
		if i == m.settingsCursor {
			prefix = "▶ "
		}

		var line string
		if i == settingsFieldSave {
			line = prefix + row.value
		} else if m.settingsEditing && i == m.settingsCursor {
			line = fmt.Sprintf("%s%-16s %s", prefix, row.label+":", m.settingsInput.View())
		} else {
			line = fmt.Sprintf("%s%-16s %s", prefix, row.label+":", row.value)
		}

		if i == m.settingsCursor {
			line = selectedItemStyle.Render(line)
		}
		lines = append(lines, line)
	}

	lines = append(lines, "")
	if m.settingsEditing {
		lines = append(lines, mutedStyle.Render("編輯中: 輸入新值後按 Enter 確認 • Esc 取消"))
	} else {
		lines = append(lines, mutedStyle.Render("操作: ↑/↓ 選擇 • ←/→ 或 Enter 修改 • Ctrl+S 儲存 • Esc 關閉"))
	}
	if len(m.settingsDraft.CustomTransformers) > 0 {
		lines = append(lines, mutedStyle.Render(fmt.Sprintf("（保留 %d 組 custom_transformers 自訂規則）", len(m.settingsDraft.CustomTransformers))))
	}
	if m.settingsErr != nil {
		lines = append(lines, "", statusErrorStyle.Render(fmt.Sprintf("錯誤：%v", m.settingsErr)))
	}

	return focusedPanelStyle.Width(width).Height(height).Render(strings.Join(lines, "\n"))
}
