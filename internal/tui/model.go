package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/alvin999/cliptonum/internal/clipboard"
	"github.com/alvin999/cliptonum/internal/transform"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type clipboardLoadedMsg struct {
	text string
	err  error
}

type writeResultMsg struct {
	text        string
	quitOnWrite bool
	err         error
}

// Model represents the main interactive Bubble Tea state for cliptonum.
type Model struct {
	ctx          context.Context
	provider     clipboard.Provider
	registry     *transform.Registry
	transformers []transform.Transformer

	searchInput textinput.Model
	searching   bool
	showHelp    bool

	cursor   int
	width    int
	height   int
	original string
	hasText  bool

	previewText string
	previewErr  error
	statusMsg   string
	statusIsErr bool
}

// NewModel initializes the TUI model with the given clipboard provider and transformer registry.
func NewModel(ctx context.Context, provider clipboard.Provider, registry *transform.Registry) Model {
	if registry == nil {
		registry = transform.NewDefaultRegistry()
	}

	ti := textinput.New()
	ti.Placeholder = "搜尋轉換器 (輸入關鍵字)..."
	ti.CharLimit = 64
	ti.Width = 28

	m := Model{
		ctx:          ctx,
		provider:     provider,
		registry:     registry,
		transformers: registry.List(),
		searchInput:  ti,
		width:        100,
		height:       28,
	}
	m.recomputePreview()
	return m
}

func (m Model) Init() tea.Cmd {
	return m.loadClipboardCmd()
}

func (m Model) loadClipboardCmd() tea.Cmd {
	return func() tea.Msg {
		if m.provider == nil {
			return clipboardLoadedMsg{err: clipboard.ErrUnavailable}
		}
		text, err := m.provider.ReadText(m.ctx)
		return clipboardLoadedMsg{text: text, err: err}
	}
}

func (m Model) writeClipboardCmd(text string, quitOnWrite bool) tea.Cmd {
	return func() tea.Msg {
		if m.provider == nil {
			return writeResultMsg{err: clipboard.ErrUnavailable}
		}
		err := m.provider.WriteText(m.ctx, text)
		return writeResultMsg{text: text, quitOnWrite: quitOnWrite, err: err}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case clipboardLoadedMsg:
		if msg.err != nil {
			if errors.Is(msg.err, clipboard.ErrEmpty) {
				m.original = ""
				m.hasText = false
				m.statusMsg = "剪貼簿目前為空"
				m.statusIsErr = false
			} else {
				m.statusMsg = fmt.Sprintf("讀取失敗: %v", msg.err)
				m.statusIsErr = true
			}
		} else {
			m.original = msg.text
			m.hasText = true
			m.statusMsg = fmt.Sprintf("已載入剪貼簿 (%d 字元)", utf8.RuneCountInString(msg.text))
			m.statusIsErr = false
		}
		m.recomputePreview()
		return m, nil

	case writeResultMsg:
		if msg.err != nil {
			m.statusMsg = fmt.Sprintf("寫入失敗: %v", msg.err)
			m.statusIsErr = true
			return m, nil
		}
		m.original = msg.text
		m.hasText = true
		m.statusMsg = "已寫回系統剪貼簿"
		m.statusIsErr = false
		m.recomputePreview()
		if msg.quitOnWrite {
			return m, tea.Quit
		}
		return m, nil

	case tea.KeyMsg:
		if m.searching {
			return m.handleSearchKey(msg)
		}
		return m.handleNormalKey(msg)
	}

	return m, nil
}

func (m Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.searching = false
		m.searchInput.Blur()
		m.searchInput.SetValue("")
		m.applyFilter()
		return m, nil
	case "enter":
		m.searching = false
		m.searchInput.Blur()
		return m, nil
	}

	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	m.applyFilter()
	return m, cmd
}

func (m Model) handleNormalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "esc":
		if m.showHelp {
			m.showHelp = false
			return m, nil
		}
		if m.searchInput.Value() != "" {
			m.searchInput.SetValue("")
			m.applyFilter()
			return m, nil
		}
		return m, tea.Quit
	case "?":
		m.showHelp = !m.showHelp
		return m, nil
	case "/":
		m.searching = true
		m.searchInput.Focus()
		return m, textinput.Blink
	case "r":
		m.statusMsg = "重新讀取剪貼簿中..."
		m.statusIsErr = false
		return m, m.loadClipboardCmd()
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
			m.recomputePreview()
		}
		return m, nil
	case "down", "j":
		if m.cursor < len(m.transformers)-1 {
			m.cursor++
			m.recomputePreview()
		}
		return m, nil
	case "home", "g":
		m.cursor = 0
		m.recomputePreview()
		return m, nil
	case "end", "G":
		if len(m.transformers) > 0 {
			m.cursor = len(m.transformers) - 1
			m.recomputePreview()
		}
		return m, nil
	case "enter":
		return m.applySelected(true)
	case "y":
		return m.applySelected(false)
	}
	return m, nil
}

func (m Model) applySelected(quitOnWrite bool) (tea.Model, tea.Cmd) {
	if !m.hasText {
		m.statusMsg = "剪貼簿沒有可轉換的文字"
		m.statusIsErr = true
		return m, nil
	}
	if m.previewErr != nil {
		m.statusMsg = fmt.Sprintf("無法套用: %v", m.previewErr)
		m.statusIsErr = true
		return m, nil
	}
	return m, m.writeClipboardCmd(m.previewText, quitOnWrite)
}

func (m *Model) applyFilter() {
	m.transformers = m.registry.Filter(m.searchInput.Value())
	if m.cursor >= len(m.transformers) {
		m.cursor = max(0, len(m.transformers)-1)
	}
	m.recomputePreview()
}

func (m *Model) recomputePreview() {
	if len(m.transformers) == 0 || m.cursor >= len(m.transformers) {
		m.previewText = ""
		m.previewErr = nil
		return
	}
	if !m.hasText {
		m.previewText = ""
		m.previewErr = nil
		return
	}
	t := m.transformers[m.cursor]
	out, err := t.Transform(m.original)
	m.previewText = out
	m.previewErr = err
}

func (m Model) View() string {
	if m.width <= 0 {
		m.width = 100
	}
	if m.height <= 0 {
		m.height = 28
	}

	header := m.renderHeader()
	footer := m.renderFooter()
	bodyHeight := max(10, m.height-lipgloss.Height(header)-lipgloss.Height(footer)-2)

	var body string
	if m.showHelp {
		body = m.renderHelpPanel(m.width-2, bodyHeight)
	} else if m.width >= 84 {
		leftW := max(30, m.width*38/100)
		rightW := max(30, m.width-leftW-4)
		left := m.renderTransformerList(leftW, bodyHeight)
		right := m.renderPreviewPanel(rightW, bodyHeight)
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
	} else {
		topH := max(6, bodyHeight/2)
		botH := max(6, bodyHeight-topH-1)
		top := m.renderTransformerList(m.width-2, topH)
		bot := m.renderPreviewPanel(m.width-2, botH)
		body = lipgloss.JoinVertical(lipgloss.Left, top, bot)
	}

	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) renderHeader() string {
	backend := "unknown"
	if m.provider != nil {
		backend = m.provider.Name()
	}
	title := headerStyle.Render("cliptonum TUI")
	backendBadge := badgeStyle.Render("後端: " + backend)

	status := ""
	if m.statusMsg != "" {
		if m.statusIsErr {
			status = statusErrorStyle.Render("  " + m.statusMsg)
		} else {
			status = statusSuccessStyle.Render("  " + m.statusMsg)
		}
	}

	return lipgloss.JoinHorizontal(lipgloss.Center, title, " ", backendBadge, status)
}

func (m Model) renderTransformerList(width, height int) string {
	var b strings.Builder
	b.WriteString(sectionTitleStyle.Render("轉換器清單"))
	b.WriteByte('\n')

	if m.searching {
		b.WriteString(m.searchInput.View())
		b.WriteByte('\n')
	} else if q := m.searchInput.Value(); q != "" {
		b.WriteString(mutedStyle.Render("篩選: " + q + " (按 Esc 清除)"))
		b.WriteByte('\n')
	}

	maxItems := max(3, height-4)
	start := 0
	if m.cursor >= maxItems {
		start = m.cursor - maxItems + 1
	}
	end := min(len(m.transformers), start+maxItems)

	if len(m.transformers) == 0 {
		b.WriteString(mutedStyle.Render("  找不到符合的轉換器"))
	} else {
		for i := start; i < end; i++ {
			t := m.transformers[i]
			prefix := "  "
			line := fmt.Sprintf("%s%s", prefix, t.Name())
			if i == m.cursor {
				prefix = "> "
				line = selectedItemStyle.Width(max(10, width-4)).Render(prefix + t.Name())
			} else {
				line = normalItemStyle.Render(line)
			}
			b.WriteString(line)
			if i < end-1 {
				b.WriteByte('\n')
			}
		}
	}

	style := focusedPanelStyle
	if m.searching {
		style = focusedPanelStyle.BorderForeground(colorAccent)
	}
	return style.Width(width).Height(height).Render(b.String())
}

func (m Model) renderPreviewPanel(width, height int) string {
	var b strings.Builder

	var desc string
	if len(m.transformers) > 0 && m.cursor < len(m.transformers) {
		desc = m.transformers[m.cursor].Description()
	}

	b.WriteString(sectionTitleStyle.Render("原始剪貼簿內容"))
	b.WriteByte('\n')
	if !m.hasText {
		b.WriteString(mutedStyle.Render("(無文字內容)"))
	} else {
		b.WriteString(truncatePreview(m.original, max(20, width-4), max(2, height/3-1)))
	}
	b.WriteString("\n\n")

	b.WriteString(sectionTitleStyle.Render("即時轉換預覽"))
	if desc != "" {
		b.WriteString("  " + mutedStyle.Render(desc))
	}
	b.WriteByte('\n')

	if !m.hasText {
		b.WriteString(mutedStyle.Render("(等待剪貼簿內容)"))
	} else if m.previewErr != nil {
		b.WriteString(statusWarnStyle.Render(fmt.Sprintf("轉換錯誤: %v", m.previewErr)))
	} else {
		b.WriteString(truncatePreview(m.previewText, max(20, width-4), max(3, height/2-2)))
	}

	return panelStyle.Width(width).Height(height).Render(b.String())
}

func (m Model) renderHelpPanel(width, height int) string {
	help := strings.Join([]string{
		sectionTitleStyle.Render("快捷鍵說明"),
		"",
		"  ↑ / k       向上選擇轉換器",
		"  ↓ / j       向下選擇轉換器",
		"  /           搜尋轉換器 (Enter 確認, Esc 清除)",
		"  Enter       套用轉換並寫回剪貼簿後退出",
		"  y           套用轉換並寫回剪貼簿 (保留畫面)",
		"  r           重新讀取系統剪貼簿",
		"  ?           開啟 / 關閉說明",
		"  q / Esc     退出",
	}, "\n")
	return focusedPanelStyle.Width(width).Height(height).Render(help)
}

func (m Model) renderFooter() string {
	if m.searching {
		return mutedStyle.Render("搜尋模式: 輸入關鍵字 | Enter 確認 | Esc 取消")
	}
	return mutedStyle.Render("↑/↓,j/k 移動 • Enter 套用並退出 • y 套用並停留 • / 搜尋 • r 重讀 • ? 說明 • q 退出")
}

func truncatePreview(s string, maxWidth, maxLines int) string {
	if s == "" {
		return "(空字串)"
	}
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	truncatedLines := false
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		truncatedLines = true
	}
	for i, line := range lines {
		runes := []rune(line)
		if len(runes) > maxWidth {
			lines[i] = string(runes[:max(1, maxWidth-1)]) + "…"
		}
	}
	if truncatedLines {
		lines = append(lines, mutedStyle.Render("… (尚有更多行)"))
	}
	return strings.Join(lines, "\n")
}
