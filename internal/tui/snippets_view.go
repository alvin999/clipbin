package tui

import (
	"fmt"
	"strings"

	"github.com/alvin999/clipbin/internal/snippets"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m Model) currentSnippetItems() []snippets.ItemRef {
	query := ""
	if m.mode == modeSnippets {
		query = m.searchInput.Value()
	}
	return m.snippets.ItemsInGroup(m.snippetGroupIdx, query)
}

func (m *Model) clampSnippetSelection() {
	if len(m.snippets.Groups) == 0 {
		m.snippetGroupIdx = -1
	} else if m.snippetGroupIdx >= len(m.snippets.Groups) {
		m.snippetGroupIdx = len(m.snippets.Groups) - 1
	} else if m.snippetGroupIdx < -1 {
		m.snippetGroupIdx = -1
	}
	items := m.currentSnippetItems()
	if len(items) == 0 {
		m.snippetCursor = 0
		return
	}
	if m.snippetCursor >= len(items) {
		m.snippetCursor = len(items) - 1
	}
	if m.snippetCursor < 0 {
		m.snippetCursor = 0
	}
}

func (m *Model) switchSnippetGroup(delta int) {
	total := len(m.snippets.Groups)
	if total == 0 {
		m.snippetGroupIdx = -1
		m.snippetCursor = 0
		m.previewScroll = 0
		return
	}
	// Cycle across: -1 (全部), 0..total-1
	span := total + 1
	pos := m.snippetGroupIdx + 1 // 0..total
	next := (pos + delta + span) % span
	m.snippetGroupIdx = next - 1
	m.snippetCursor = 0
	m.previewScroll = 0
}

func (m Model) applySnippetAt(idx int, quitOnWrite bool) (tea.Model, tea.Cmd) {
	items := m.currentSnippetItems()
	if idx < 0 || idx >= len(items) {
		m.statusMsg = "沒有可選取的常用片段"
		m.statusIsErr = true
		return m, nil
	}
	m.snippetCursor = idx
	return m, m.writeClipboardCmd(items[idx].Snippet.Content, quitOnWrite)
}

func (m Model) sendSnippetToTransform() (tea.Model, tea.Cmd) {
	items := m.currentSnippetItems()
	if len(items) == 0 || m.snippetCursor >= len(items) {
		return m, nil
	}
	ref := items[m.snippetCursor]
	m.original = ref.Snippet.Content
	m.hasText = true
	m.previewScroll = 0
	m.mode = modeTransform
	m.recomputePreview()
	m.statusMsg = fmt.Sprintf("已載入片段「%s」至編輯／轉換", ref.Snippet.Title)
	m.statusIsErr = false
	return m, nil
}

func (m Model) moveSelectedSnippetOrder(delta int) (tea.Model, tea.Cmd) {
	if m.snippetGroupIdx < 0 {
		m.statusMsg = "請先切換至單一群組再調整 1–9 排序"
		m.statusIsErr = true
		return m, nil
	}
	if strings.TrimSpace(m.searchInput.Value()) != "" {
		m.statusMsg = "搜尋篩選中無法調整排序（請先按 Esc 清除）"
		m.statusIsErr = true
		return m, nil
	}
	items := m.currentSnippetItems()
	if len(items) == 0 || m.snippetCursor >= len(items) {
		return m, nil
	}
	ref := items[m.snippetCursor]
	newIdx, ok := m.snippets.MoveSnippet(ref.GroupIndex, ref.ItemIndex, delta)
	if !ok {
		return m, nil
	}
	if err := m.saveSnippetsStore(); err != nil {
		m.statusMsg = fmt.Sprintf("儲存片段排序失敗: %v", err)
		m.statusIsErr = true
		return m, nil
	}
	m.snippetCursor = newIdx
	m.statusMsg = fmt.Sprintf("已移動「%s」至第 %d 順位", ref.Snippet.Title, newIdx+1)
	m.statusIsErr = false
	return m, nil
}

func (m Model) deleteSelectedSnippet() (tea.Model, tea.Cmd) {
	items := m.currentSnippetItems()
	if len(items) == 0 || m.snippetCursor >= len(items) {
		return m, nil
	}
	ref := items[m.snippetCursor]
	if err := m.snippets.DeleteSnippet(ref.GroupIndex, ref.ItemIndex); err != nil {
		m.statusMsg = fmt.Sprintf("刪除片段失敗: %v", err)
		m.statusIsErr = true
		return m, nil
	}
	if err := m.saveSnippetsStore(); err != nil {
		m.statusMsg = fmt.Sprintf("儲存片段失敗: %v", err)
		m.statusIsErr = true
		return m, nil
	}
	m.clampSnippetSelection()
	m.previewScroll = 0
	m.statusMsg = fmt.Sprintf("已刪除片段「%s」", ref.Snippet.Title)
	m.statusIsErr = false
	return m, nil
}

func (m Model) reloadSnippets() (tea.Model, tea.Cmd) {
	path := m.snippetsPath
	if path == "" {
		var err error
		path, err = snippets.DefaultPath()
		if err != nil {
			m.statusMsg = fmt.Sprintf("讀取片段路徑失敗: %v", err)
			m.statusIsErr = true
			return m, nil
		}
		m.snippetsPath = path
	}
	st, err := snippets.Load(path)
	if err != nil {
		m.statusMsg = fmt.Sprintf("重新載入片段失敗: %v", err)
		m.statusIsErr = true
		return m, nil
	}
	m.snippets = st
	m.clampSnippetSelection()
	m.previewScroll = 0
	m.statusMsg = "已重新載入常用片段"
	m.statusIsErr = false
	return m, nil
}

func (m Model) saveSnippetsStore() error {
	path := m.snippetsPath
	if path == "" {
		var err error
		path, err = snippets.DefaultPath()
		if err != nil {
			return err
		}
		m.snippetsPath = path
	}
	return snippets.Save(path, m.snippets)
}

func (m Model) renderSnippetList(width, height int) string {
	var b strings.Builder
	b.WriteString(sectionTitleStyle.Render("常用片段群組"))
	b.WriteByte('\n')

	// Group tabs bar: wrap across lines cleanly without truncating ANSI escape sequences.
	availW := max(12, width-4)
	type tabItem struct {
		text   string
		active bool
	}
	tabs := make([]tabItem, 0, len(m.snippets.Groups)+1)
	tabs = append(tabs, tabItem{text: "全部", active: m.snippetGroupIdx < 0})
	for i, g := range m.snippets.Groups {
		tabs = append(tabs, tabItem{
			text:   fmt.Sprintf("%s(%d)", g.Name, len(g.Items)),
			active: i == m.snippetGroupIdx,
		})
	}

	var groupLines []string
	var curLineParts []string
	curW := 0
	for _, tab := range tabs {
		// Each tab has Padding(0, 1) -> +2 columns.
		plain := truncateByWidth(tab.text, max(4, availW-2))
		tabW := lipgloss.Width(plain) + 2
		sepW := 0
		if len(curLineParts) > 0 {
			sepW = 1
		}
		if len(curLineParts) > 0 && curW+sepW+tabW > availW {
			groupLines = append(groupLines, strings.Join(curLineParts, " "))
			curLineParts = nil
			curW = 0
			sepW = 0
		}
		rendered := inactiveTabStyle.Render(plain)
		if tab.active {
			rendered = activeTabStyle.Render(plain)
		}
		curLineParts = append(curLineParts, rendered)
		curW += sepW + tabW
	}
	if len(curLineParts) > 0 {
		groupLines = append(groupLines, strings.Join(curLineParts, " "))
	}

	for _, gl := range groupLines {
		b.WriteString(gl)
		b.WriteByte('\n')
	}

	headerLines := 1 + len(groupLines)
	if m.searching {
		b.WriteString(m.searchInput.View())
		b.WriteByte('\n')
		headerLines++
	} else if q := m.searchInput.Value(); q != "" {
		b.WriteString(mutedStyle.Render("篩選: " + q + " (按 Esc 清除)"))
		b.WriteByte('\n')
		headerLines++
	}

	items := m.currentSnippetItems()
	maxItems := max(1, height-headerLines-2)
	start := 0
	if m.snippetCursor >= maxItems {
		start = m.snippetCursor - maxItems + 1
	}
	end := min(len(items), start+maxItems)

	if len(items) == 0 {
		b.WriteString(mutedStyle.Render("  目前無常用片段（按 a 新增）"))
	} else {
		for i := start; i < end; i++ {
			ref := items[i]
			idxPrefix := "  "
			if i < 9 {
				idxPrefix = fmt.Sprintf("%d.", i+1)
			}
			shortcutBadge := ""
			if ref.Snippet.Shortcut != "" {
				shortcutBadge = "[" + ref.Snippet.Shortcut + "] "
			}
			groupPrefix := ""
			if m.snippetGroupIdx < 0 {
				groupPrefix = ref.Group.Name + " / "
			}
			prefix := idxPrefix + " "
			labelMaxW := max(8, width-4-lipgloss.Width(prefix))
			label := truncateByWidth(shortcutBadge+groupPrefix+ref.Snippet.Title, labelMaxW)
			if i == m.snippetCursor {
				b.WriteString(selectedItemStyle.Width(max(10, width-4)).Render(prefix + label))
			} else {
				b.WriteString(normalItemStyle.Render(prefix + label))
			}
			if i < end-1 {
				b.WriteByte('\n')
			}
		}
	}

	style := focusedPanelStyle
	if m.searching {
		style = focusedPanelStyle.BorderForeground(colorAccent)
	}
	return style.Width(width).Height(height).MaxHeight(height + 2).Render(b.String())
}

func (m Model) renderSnippetPreview(width, height int) string {
	var b strings.Builder
	b.WriteString(sectionTitleStyle.Render("常用片段預覽"))
	b.WriteByte('\n')

	items := m.currentSnippetItems()
	if len(items) == 0 || m.snippetCursor >= len(items) {
		b.WriteString(mutedStyle.Render("(未選取任何片段 • 按 a 新增片段，或按 M 管理群組)"))
		return panelStyle.Width(width).Height(height).MaxHeight(height + 2).Render(b.String())
	}

	ref := items[m.snippetCursor]
	metaParts := []string{
		"群組: " + ref.Group.Name,
		"標題: " + ref.Snippet.Title,
	}
	if ref.Snippet.Shortcut != "" {
		metaParts = append(metaParts, "短碼: "+ref.Snippet.Shortcut)
	}
	if len(ref.Snippet.Tags) > 0 {
		metaParts = append(metaParts, "標籤: "+strings.Join(ref.Snippet.Tags, ", "))
	}
	metaLine := truncateByWidth(strings.Join(metaParts, " | "), max(10, width-6))
	b.WriteString(mutedStyle.Render(metaLine))
	b.WriteString("\n\n")
	b.WriteString(truncatePreviewWithScroll(ref.Snippet.Content, max(20, width-6), max(4, height-6), m.previewScroll))

	return panelStyle.Width(width).Height(height).MaxHeight(height + 2).Render(b.String())
}
