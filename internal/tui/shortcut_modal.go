package tui

import (
	"fmt"
	"strings"

	"github.com/alvin999/clipbin/internal/shortcut"
	"github.com/alvin999/clipbin/internal/transform"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	shortcutOptTUI = iota
	shortcutOptTUIFocus
	shortcutOptApply
	shortcutOptRemove
)

type shortcutSavedMsg struct {
	res    shortcut.Result
	err    error
	remove bool
}

func newShortcutInput() textinput.Model {
	ti := textinput.New()
	ti.Placeholder = "V"
	ti.CharLimit = 1
	ti.Width = 6
	return ti
}

func (m *Model) openShortcutModal() {
	m.showHelp = false
	m.showShortcut = true
	m.shortcutStep = 0
	m.shortcutOption = shortcutOptTUI
	m.shortcutHint = ""
	m.shortcutErr = nil
	m.shortcutInput.SetValue("V")
	m.shortcutInput.Blur()
	if list, err := shortcut.List(); err == nil {
		m.shortcutExisting = list
	} else {
		m.shortcutExisting = nil
	}
}

func (m Model) selectedTransformerForShortcut() (transform.Transformer, bool) {
	if len(m.transformers) == 0 || m.cursor < 0 || m.cursor >= len(m.transformers) {
		return nil, false
	}
	return m.transformers[m.cursor], true
}

func (m Model) handleShortcutKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.shortcutHint != "" {
		switch msg.String() {
		case "esc", "enter", "q":
			m.showShortcut = false
			m.shortcutHint = ""
		}
		return m, nil
	}

	if m.shortcutStep == 1 {
		switch msg.String() {
		case "esc":
			m.shortcutStep = 0
			m.shortcutErr = nil
			m.shortcutInput.Blur()
			return m, nil
		case "enter":
			return m.submitShortcut()
		}
		var cmd tea.Cmd
		m.shortcutInput, cmd = m.shortcutInput.Update(msg)
		return m, cmd
	}

	// Step 0: select action
	switch msg.String() {
	case "esc", "q":
		m.showShortcut = false
		return m, nil
	case "up", "k":
		if m.shortcutOption > 0 {
			m.shortcutOption--
		}
		return m, nil
	case "down", "j":
		if m.shortcutOption < shortcutOptRemove {
			m.shortcutOption++
		}
		return m, nil
	case "enter":
		if m.shortcutOption == shortcutOptRemove {
			return m, func() tea.Msg {
				res, err := shortcut.RemoveAll()
				return shortcutSavedMsg{res: res, err: err, remove: true}
			}
		}
		if m.shortcutOption == shortcutOptApply {
			if _, ok := m.selectedTransformerForShortcut(); !ok {
				m.shortcutErr = fmt.Errorf("目前沒有可綁定的轉換器")
				return m, nil
			}
			m.shortcutInput.SetValue("D")
		} else {
			m.shortcutInput.SetValue("V")
		}
		m.shortcutStep = 1
		m.shortcutErr = nil
		m.shortcutInput.Focus()
		return m, textinput.Blink
	}

	return m, nil
}

func (m Model) submitShortcut() (tea.Model, tea.Cmd) {
	key, err := shortcut.NormalizeKey(m.shortcutInput.Value())
	if err != nil {
		m.shortcutErr = err
		return m, nil
	}

	req := shortcut.Request{
		Action:    shortcut.ActionTUI,
		Key:       key,
		FocusMode: m.shortcutOption == shortcutOptTUIFocus,
	}
	if m.shortcutOption == shortcutOptApply {
		tr, ok := m.selectedTransformerForShortcut()
		if !ok {
			m.shortcutErr = fmt.Errorf("目前沒有可綁定的轉換器")
			return m, nil
		}
		req.Action = shortcut.ActionApply
		req.TransformerID = tr.ID()
		req.TransformerName = tr.Name()
	}

	return m, func() tea.Msg {
		res, createErr := shortcut.Create(req)
		return shortcutSavedMsg{res: res, err: createErr}
	}
}

func (m Model) renderShortcutPanel(width, height int) string {
	var lines []string
	lines = append(lines, sectionTitleStyle.Render("全域快速鍵設定（免背景常駐・企業資安友善）"))
	lines = append(lines, "")

	if m.shortcutHint != "" {
		lines = append(lines, statusSuccessStyle.Render("已產生設定指引："))
		lines = append(lines, "")
		lines = append(lines, "  "+m.shortcutHint)
		lines = append(lines, "")
		lines = append(lines, mutedStyle.Render("按 Enter 或 Esc 關閉"))
		return focusedPanelStyle.Width(width).Height(height).Render(strings.Join(lines, "\n"))
	}

	applyLabel := "設定快速鍵：直接執行剪貼簿轉換（無介面瞬間轉換）"
	if tr, ok := m.selectedTransformerForShortcut(); ok {
		applyLabel = fmt.Sprintf("設定快速鍵：直接執行剪貼簿轉換（%s / %s）", tr.Name(), tr.ID())
	}

	if m.shortcutStep == 0 {
		lines = append(lines, "請選擇要設定的全域快速鍵動作（↑/↓ 移動，Enter 確認，Esc 取消）：")
		lines = append(lines, "")

		focusLabel := "設定快速鍵：喚起 clipbin 主介面（Windows Terminal 專注模式・無邊框）"
		if !shortcut.HasWindowsTerminal() {
			focusLabel += " [未偵測到 wt.exe]"
		}

		opts := []string{
			"設定快速鍵：喚起 clipbin 主介面（標準模式）",
			focusLabel,
			applyLabel,
			"移除所有已建立的 clipbin 快速鍵捷徑",
		}
		for i, label := range opts {
			if i == m.shortcutOption {
				lines = append(lines, selectedItemStyle.Width(max(10, width-4)).Render("> "+label))
			} else {
				lines = append(lines, normalItemStyle.Render("  "+label))
			}
		}

		if len(m.shortcutExisting) > 0 {
			lines = append(lines, "")
			lines = append(lines, mutedStyle.Render("目前已建立捷徑: "+strings.Join(m.shortcutExisting, ", ")))
		}
	} else {
		actionDesc := "喚起 clipbin 主介面（標準模式）"
		switch m.shortcutOption {
		case shortcutOptTUIFocus:
			actionDesc = "喚起 clipbin 主介面（Windows Terminal 專注模式）"
		case shortcutOptApply:
			if tr, ok := m.selectedTransformerForShortcut(); ok {
				actionDesc = fmt.Sprintf("直接執行剪貼簿轉換「%s」", tr.Name())
			}
		}
		lines = append(lines, fmt.Sprintf("綁定動作：%s", actionDesc))
		lines = append(lines, "")
		lines = append(lines, "請輸入單一英數字（A-Z 或 0-9），系統將自動綁定為 Ctrl + Alt + <按鍵>：")
		lines = append(lines, "")
		lines = append(lines, "  Ctrl + Alt + "+m.shortcutInput.View())
		lines = append(lines, "")
		lines = append(lines, mutedStyle.Render("按 Enter 套用設定 • 按 Esc 返回上一步"))
	}

	if m.shortcutErr != nil {
		lines = append(lines, "")
		lines = append(lines, statusErrorStyle.Render(fmt.Sprintf("錯誤：%v", m.shortcutErr)))
	}

	return focusedPanelStyle.Width(width).Height(height).Render(strings.Join(lines, "\n"))
}
