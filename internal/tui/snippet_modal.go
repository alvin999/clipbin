package tui

import (
	"fmt"
	"strings"

	"github.com/alvin999/clipbin/internal/snippets"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	snipFieldGroup = iota
	snipFieldTitle
	snipFieldShortcut
	snipFieldTags
	snipFieldContent
	snipFieldSave
	snipFieldCount
)

func newSnippetTitleInput() textinput.Model {
	ti := textinput.New()
	ti.Placeholder = "例如：公司統編、主要匯款帳戶"
	ti.CharLimit = 80
	ti.Width = 44
	return ti
}

func newSnippetShortcutInput() textinput.Model {
	ti := textinput.New()
	ti.Placeholder = "選填，例如：ubn、bank、mail"
	ti.CharLimit = 32
	ti.Width = 32
	return ti
}

func newSnippetTagsInput() textinput.Model {
	ti := textinput.New()
	ti.Placeholder = "選填，以逗號分隔，例如：發票, 財務"
	ti.CharLimit = 120
	ti.Width = 44
	return ti
}

func newSnippetContentArea() textarea.Model {
	ta := textarea.New()
	ta.Placeholder = "輸入常用片段內容（支援多行）..."
	ta.ShowLineNumbers = false
	ta.CharLimit = 0
	ta.SetWidth(52)
	ta.SetHeight(6)
	return ta
}

func newGroupNameInput() textinput.Model {
	ti := textinput.New()
	ti.Placeholder = "輸入群組名稱，例如：客戶回覆"
	ti.CharLimit = 60
	ti.Width = 38
	return ti
}

func newQuickSnipInput() textinput.Model {
	ti := textinput.New()
	ti.Placeholder = "輸入片段短碼 (如 ubn、mail)..."
	ti.CharLimit = 32
	ti.Width = 30
	return ti
}

func (m Model) handleQuickSnipKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.quickSnipActive = false
		m.quickSnipInput.Blur()
		return m, m.syncImagePreviewCmd()
	case "enter":
		key := strings.TrimSpace(m.quickSnipInput.Value())
		if key == "" {
			m.quickSnipActive = false
			m.quickSnipInput.Blur()
			return m, m.syncImagePreviewCmd()
		}
		g, item, ok := m.snippets.FindByKey(key)
		if !ok {
			m.statusMsg = fmt.Sprintf("找不到短碼「%s」", key)
			m.statusIsErr = true
			m.quickSnipActive = false
			m.quickSnipInput.Blur()
			return m, m.syncImagePreviewCmd()
		}
		m.quickSnipActive = false
		m.quickSnipInput.Blur()
		m.statusMsg = fmt.Sprintf("已複製常用片段：[%s] %s", g.Name, item.Title)
		m.statusIsErr = false
		return m, m.writeClipboardCmd(item.Content, m.quitOnEnter)
	}
	var cmd tea.Cmd
	m.quickSnipInput, cmd = m.quickSnipInput.Update(msg)
	return m, cmd
}

func (m *Model) openNewSnippetModal(prefillContent string) {
	if len(m.snippets.Groups) == 0 {
		_, _ = m.snippets.AddGroup("預設群組", "")
	}
	m.showHelp = false
	m.showShortcut = false
	m.showSettings = false
	m.showGroupModal = false
	m.showSnippetModal = true
	m.snipModalEdit = false
	m.snipSrcGroupIdx = -1
	m.snipSrcItemIdx = -1
	m.snipTargetGroupIdx = max(0, m.snippetGroupIdx)
	if m.snipTargetGroupIdx >= len(m.snippets.Groups) {
		m.snipTargetGroupIdx = 0
	}
	m.snipModalField = snipFieldTitle
	m.snipModalErr = nil

	m.snipTitleInput.SetValue("")
	m.snipShortcutInput.SetValue("")
	m.snipTagsInput.SetValue("")
	m.snipContentArea.SetValue(prefillContent)
	m.syncSnippetModalFocus()
}

func (m *Model) openEditSnippetModal() {
	items := m.currentSnippetItems()
	if len(items) == 0 || m.snippetCursor >= len(items) {
		m.statusMsg = "請先選取要編輯的片段"
		m.statusIsErr = true
		return
	}
	ref := items[m.snippetCursor]
	m.showHelp = false
	m.showShortcut = false
	m.showSettings = false
	m.showGroupModal = false
	m.showSnippetModal = true
	m.snipModalEdit = true
	m.snipSrcGroupIdx = ref.GroupIndex
	m.snipSrcItemIdx = ref.ItemIndex
	m.snipTargetGroupIdx = ref.GroupIndex
	m.snipModalField = snipFieldTitle
	m.snipModalErr = nil

	m.snipTitleInput.SetValue(ref.Snippet.Title)
	m.snipTitleInput.CursorEnd()
	m.snipShortcutInput.SetValue(ref.Snippet.Shortcut)
	m.snipShortcutInput.CursorEnd()
	m.snipTagsInput.SetValue(strings.Join(ref.Snippet.Tags, ", "))
	m.snipTagsInput.CursorEnd()
	m.snipContentArea.SetValue(ref.Snippet.Content)
	m.syncSnippetModalFocus()
}

func (m *Model) syncSnippetModalFocus() {
	m.snipTitleInput.Blur()
	m.snipShortcutInput.Blur()
	m.snipTagsInput.Blur()
	m.snipContentArea.Blur()

	switch m.snipModalField {
	case snipFieldTitle:
		m.snipTitleInput.Focus()
	case snipFieldShortcut:
		m.snipShortcutInput.Focus()
	case snipFieldTags:
		m.snipTagsInput.Focus()
	case snipFieldContent:
		m.snipContentArea.Focus()
	}
}

func (m Model) handleSnippetModalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.showSnippetModal = false
		m.snipModalErr = nil
		return m, m.syncImagePreviewCmd()
	case "ctrl+s":
		return m.saveSnippetModal()
	case "tab":
		m.snipModalField = (m.snipModalField + 1) % snipFieldCount
		m.syncSnippetModalFocus()
		return m, nil
	case "shift+tab":
		m.snipModalField = (m.snipModalField - 1 + snipFieldCount) % snipFieldCount
		m.syncSnippetModalFocus()
		return m, nil
	}

	if m.snipModalField == snipFieldGroup {
		switch msg.String() {
		case "left", "h":
			if len(m.snippets.Groups) > 0 {
				m.snipTargetGroupIdx = (m.snipTargetGroupIdx - 1 + len(m.snippets.Groups)) % len(m.snippets.Groups)
			}
			return m, nil
		case "right", "l", " ":
			if len(m.snippets.Groups) > 0 {
				m.snipTargetGroupIdx = (m.snipTargetGroupIdx + 1) % len(m.snippets.Groups)
			}
			return m, nil
		case "up", "k":
			m.snipModalField = snipFieldSave
			m.syncSnippetModalFocus()
			return m, nil
		case "down", "j", "enter":
			m.snipModalField = snipFieldTitle
			m.syncSnippetModalFocus()
			return m, nil
		}
		return m, nil
	}

	if m.snipModalField == snipFieldSave {
		switch msg.String() {
		case "enter", " ":
			return m.saveSnippetModal()
		case "up", "k":
			m.snipModalField = snipFieldContent
			m.syncSnippetModalFocus()
			return m, nil
		case "down", "j":
			m.snipModalField = snipFieldGroup
			m.syncSnippetModalFocus()
			return m, nil
		}
		return m, nil
	}

	if m.snipModalField != snipFieldContent {
		switch msg.String() {
		case "up":
			m.snipModalField = (m.snipModalField - 1 + snipFieldCount) % snipFieldCount
			m.syncSnippetModalFocus()
			return m, nil
		case "down", "enter":
			m.snipModalField = (m.snipModalField + 1) % snipFieldCount
			m.syncSnippetModalFocus()
			return m, nil
		}
	}

	var cmd tea.Cmd
	switch m.snipModalField {
	case snipFieldTitle:
		m.snipTitleInput, cmd = m.snipTitleInput.Update(msg)
	case snipFieldShortcut:
		m.snipShortcutInput, cmd = m.snipShortcutInput.Update(msg)
	case snipFieldTags:
		m.snipTagsInput, cmd = m.snipTagsInput.Update(msg)
	case snipFieldContent:
		m.snipContentArea, cmd = m.snipContentArea.Update(msg)
	}
	return m, cmd
}

func (m Model) saveSnippetModal() (tea.Model, tea.Cmd) {
	var tags []string
	for _, part := range strings.Split(m.snipTagsInput.Value(), ",") {
		if t := strings.TrimSpace(part); t != "" {
			tags = append(tags, t)
		}
	}
	item := snippets.Snippet{
		Title:    strings.TrimSpace(m.snipTitleInput.Value()),
		Shortcut: strings.TrimSpace(m.snipShortcutInput.Value()),
		Tags:     tags,
		Content:  m.snipContentArea.Value(),
	}

	if m.snipModalEdit {
		targetGroup, targetIdx, err := m.snippets.UpdateSnippet(m.snipSrcGroupIdx, m.snipSrcItemIdx, m.snipTargetGroupIdx, item)
		if err != nil {
			m.snipModalErr = err
			return m, nil
		}
		if err := m.saveSnippetsStore(); err != nil {
			m.snipModalErr = err
			return m, nil
		}
		if m.mode == modeSnippets && m.snippetGroupIdx >= 0 {
			m.snippetGroupIdx = targetGroup
			m.snippetCursor = targetIdx
		}
		m.statusMsg = fmt.Sprintf("已更新常用片段「%s」", item.Title)
	} else {
		saved, err := m.snippets.AddSnippet(m.snipTargetGroupIdx, item)
		if err != nil {
			m.snipModalErr = err
			return m, nil
		}
		if err := m.saveSnippetsStore(); err != nil {
			m.snipModalErr = err
			return m, nil
		}
		if m.mode == modeSnippets {
			m.snippetGroupIdx = m.snipTargetGroupIdx
			m.snippetCursor = max(0, len(m.snippets.Groups[m.snipTargetGroupIdx].Items)-1)
		}
		m.statusMsg = fmt.Sprintf("已新增常用片段「%s」", saved.Title)
	}

	m.showSnippetModal = false
	m.snipModalErr = nil
	m.statusIsErr = false
	m.clampSnippetSelection()
	return m, m.syncImagePreviewCmd()
}

func (m Model) renderSnippetModalPanel(width, height int) string {
	title := "新增常用片段"
	if m.snipModalEdit {
		title = "編輯常用片段"
	}

	groupName := "（無群組）"
	if m.snipTargetGroupIdx >= 0 && m.snipTargetGroupIdx < len(m.snippets.Groups) {
		groupName = m.snippets.Groups[m.snipTargetGroupIdx].Name
	}

	lines := []string{
		sectionTitleStyle.Render(title),
		mutedStyle.Render("Tab / Shift+Tab 切換欄位 • Ctrl+S 儲存 • Esc 取消"),
		"",
	}

	renderRow := func(field int, label, val string) string {
		prefix := "  "
		if m.snipModalField == field {
			prefix = "▶ "
		}
		row := fmt.Sprintf("%s%-10s %s", prefix, label+":", val)
		if m.snipModalField == field {
			return selectedItemStyle.Render(row)
		}
		return row
	}

	lines = append(lines, renderRow(snipFieldGroup, "群組", groupName+"  [←/→ 切換]"))
	lines = append(lines, renderRow(snipFieldTitle, "標題", m.snipTitleInput.View()))
	lines = append(lines, renderRow(snipFieldShortcut, "短碼", m.snipShortcutInput.View()))
	lines = append(lines, renderRow(snipFieldTags, "標籤", m.snipTagsInput.View()))

	contentPrefix := "  "
	if m.snipModalField == snipFieldContent {
		contentPrefix = "▶ "
	}
	lines = append(lines, contentPrefix+"內容:")
	lines = append(lines, m.snipContentArea.View())
	lines = append(lines, "")

	savePrefix := "  "
	if m.snipModalField == snipFieldSave {
		savePrefix = "▶ "
	}
	saveLine := savePrefix + "💾 儲存片段 (Ctrl+S)"
	if m.snipModalField == snipFieldSave {
		saveLine = selectedItemStyle.Render(saveLine)
	}
	lines = append(lines, saveLine)

	if m.snipModalErr != nil {
		lines = append(lines, "", statusErrorStyle.Render(fmt.Sprintf("錯誤：%v", m.snipModalErr)))
	}

	return focusedPanelStyle.Width(width).Height(height).Render(strings.Join(lines, "\n"))
}

func (m *Model) openGroupModal() {
	m.showHelp = false
	m.showShortcut = false
	m.showSettings = false
	m.showSnippetModal = false
	m.showGroupModal = true
	m.groupModalCursor = max(0, m.snippetGroupIdx)
	if m.groupModalCursor >= len(m.snippets.Groups) {
		m.groupModalCursor = 0
	}
	m.groupModalMode = 0 // 0=list, 1=add, 2=rename
	m.groupModalErr = nil
	m.groupNameInput.Blur()
}

func (m Model) handleGroupModalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.groupModalMode != 0 {
		switch msg.String() {
		case "esc":
			m.groupModalMode = 0
			m.groupModalErr = nil
			m.groupNameInput.Blur()
			return m, nil
		case "enter":
			name := strings.TrimSpace(m.groupNameInput.Value())
			if m.groupModalMode == 1 {
				if _, err := m.snippets.AddGroup(name, ""); err != nil {
					m.groupModalErr = err
					return m, nil
				}
				m.groupModalCursor = len(m.snippets.Groups) - 1
				m.statusMsg = fmt.Sprintf("已新增群組「%s」", name)
			} else if m.groupModalMode == 2 {
				desc := ""
				if m.groupModalCursor >= 0 && m.groupModalCursor < len(m.snippets.Groups) {
					desc = m.snippets.Groups[m.groupModalCursor].Description
				}
				if err := m.snippets.RenameGroup(m.groupModalCursor, name, desc); err != nil {
					m.groupModalErr = err
					return m, nil
				}
				m.statusMsg = fmt.Sprintf("已重新命名群組為「%s」", name)
			}
			if err := m.saveSnippetsStore(); err != nil {
				m.groupModalErr = err
				return m, nil
			}
			m.groupModalMode = 0
			m.groupModalErr = nil
			m.groupNameInput.Blur()
			m.statusIsErr = false
			m.clampSnippetSelection()
			return m, nil
		}
		var cmd tea.Cmd
		m.groupNameInput, cmd = m.groupNameInput.Update(msg)
		return m, cmd
	}

	switch msg.String() {
	case "esc", "q":
		m.showGroupModal = false
		m.groupModalErr = nil
		return m, nil
	case "up", "k":
		if m.groupModalCursor > 0 {
			m.groupModalCursor--
		}
		return m, nil
	case "down", "j":
		if m.groupModalCursor < len(m.snippets.Groups)-1 {
			m.groupModalCursor++
		}
		return m, nil
	case "enter":
		if m.groupModalCursor >= 0 && m.groupModalCursor < len(m.snippets.Groups) {
			m.snippetGroupIdx = m.groupModalCursor
			m.snippetCursor = 0
			m.previewScroll = 0
		}
		m.showGroupModal = false
		return m, nil
	case "a":
		m.groupModalMode = 1
		m.groupModalErr = nil
		m.groupNameInput.SetValue("")
		m.groupNameInput.Focus()
		return m, textinput.Blink
	case "e":
		if len(m.snippets.Groups) == 0 || m.groupModalCursor >= len(m.snippets.Groups) {
			return m, nil
		}
		m.groupModalMode = 2
		m.groupModalErr = nil
		m.groupNameInput.SetValue(m.snippets.Groups[m.groupModalCursor].Name)
		m.groupNameInput.CursorEnd()
		m.groupNameInput.Focus()
		return m, textinput.Blink
	case "d":
		if len(m.snippets.Groups) <= 1 {
			m.groupModalErr = fmt.Errorf("至少需保留一個群組")
			return m, nil
		}
		if m.groupModalCursor < 0 || m.groupModalCursor >= len(m.snippets.Groups) {
			return m, nil
		}
		name := m.snippets.Groups[m.groupModalCursor].Name
		if err := m.snippets.DeleteGroup(m.groupModalCursor); err != nil {
			m.groupModalErr = err
			return m, nil
		}
		if err := m.saveSnippetsStore(); err != nil {
			m.groupModalErr = err
			return m, nil
		}
		if m.groupModalCursor >= len(m.snippets.Groups) {
			m.groupModalCursor = max(0, len(m.snippets.Groups)-1)
		}
		m.clampSnippetSelection()
		m.statusMsg = fmt.Sprintf("已刪除群組「%s」", name)
		m.statusIsErr = false
		return m, nil
	}
	return m, nil
}

func (m Model) renderGroupModalPanel(width, height int) string {
	lines := []string{
		sectionTitleStyle.Render("管理常用片段群組"),
		mutedStyle.Render("Enter 切換至此群組 • a 新增 • e 重新命名 • d 刪除 • Esc 關閉"),
		"",
	}

	for i, g := range m.snippets.Groups {
		prefix := "  "
		if i == m.groupModalCursor {
			prefix = "▶ "
		}
		line := fmt.Sprintf("%s%s (%d 筆)", prefix, g.Name, len(g.Items))
		if i == m.groupModalCursor {
			line = selectedItemStyle.Render(line)
		}
		lines = append(lines, line)
	}

	if m.groupModalMode == 1 {
		lines = append(lines, "", "新增群組名稱: "+m.groupNameInput.View())
	} else if m.groupModalMode == 2 {
		lines = append(lines, "", "新群組名稱: "+m.groupNameInput.View())
	}

	if m.groupModalErr != nil {
		lines = append(lines, "", statusErrorStyle.Render(fmt.Sprintf("錯誤：%v", m.groupModalErr)))
	}

	return focusedPanelStyle.Width(width).Height(height).Render(strings.Join(lines, "\n"))
}
