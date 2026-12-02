package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/alvin999/clipbin/internal/clipboard"
	"github.com/alvin999/clipbin/internal/shortcut"
	"github.com/alvin999/clipbin/internal/storage"
	"github.com/alvin999/clipbin/internal/transform"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type viewMode int

const (
	modeTransform viewMode = iota
	modeHistory
)

type historyFilter int

const (
	filterAll historyFilter = iota
	filterPinned
	filterText
	filterImage
)

func (f historyFilter) label() string {
	switch f {
	case filterPinned:
		return "僅釘選"
	case filterText:
		return "僅文字"
	case filterImage:
		return "僅圖片"
	default:
		return "全部"
	}
}

type clipboardLoadedMsg struct {
	text        string
	imageLoaded bool
	imageBytes  int
	err         error
}

type imageSavedMsg struct {
	path string
	err  error
}

// ExternalFocusMsg is sent when a secondary invocation wakes up the active TUI window.
type ExternalFocusMsg struct{}

type writeResultMsg struct {
	text        string
	quitOnWrite bool
	err         error
}

type historyLoadedMsg struct {
	entries []storage.Entry
	err     error
}

type watchStartedMsg struct {
	ch <-chan clipboard.Event
}

type watchEventMsg struct {
	ev clipboard.Event
	ch <-chan clipboard.Event
}

// Options customizes TUI behavior.
type Options struct {
	QuitOnEnter        bool
	MaxHistoryItems    int
	DefaultMode        string
	DefaultTransformer string
	ImageCacheDir      string
}

// Model represents the main interactive Bubble Tea state for clipbin.
type Model struct {
	ctx          context.Context
	provider     clipboard.Provider
	registry     *transform.Registry
	store        *storage.Store
	transformers []transform.Transformer
	history      []storage.Entry

	quitOnEnter     bool
	maxHistoryItems int
	imageCacheDir   string

	mode          viewMode
	historyFilter historyFilter
	searchInput   textinput.Model
	searching     bool
	editing       bool
	editArea      textarea.Model
	savingImage   bool
	savePathInput textinput.Model
	saveSrcPath   string
	previewScroll int
	showHelp      bool

	showShortcut     bool
	shortcutStep     int
	shortcutOption   int
	shortcutInput    textinput.Model
	shortcutExisting []string
	shortcutHint     string
	shortcutErr      error

	cursor        int
	historyCursor int
	width         int
	height        int
	original      string
	hasText       bool

	previewText string
	previewErr  error
	statusMsg   string
	statusIsErr bool
}

// NewModel initializes the TUI model without persistent history storage.
func NewModel(ctx context.Context, provider clipboard.Provider, registry *transform.Registry) Model {
	return NewModelWithStore(ctx, provider, registry, nil)
}

// NewModelWithStore initializes the TUI model with an optional persistent history store.
func NewModelWithStore(ctx context.Context, provider clipboard.Provider, registry *transform.Registry, store *storage.Store) Model {
	return NewModelWithOptions(ctx, provider, registry, store, Options{})
}

// NewModelWithOptions initializes the TUI model with custom options.
func NewModelWithOptions(ctx context.Context, provider clipboard.Provider, registry *transform.Registry, store *storage.Store, opts Options) Model {
	if registry == nil {
		registry = transform.NewDefaultRegistry()
	}
	if opts.MaxHistoryItems <= 0 {
		opts.MaxHistoryItems = 200
	}

	ti := textinput.New()
	ti.Placeholder = "輸入關鍵字搜尋..."
	ti.CharLimit = 64
	ti.Width = 28

	ea := textarea.New()
	ea.Placeholder = "在此直接編輯剪貼簿文字..."
	ea.ShowLineNumbers = false
	ea.CharLimit = 0

	sp := textinput.New()
	sp.Placeholder = "輸入圖片儲存路徑 (支援 .png / .jpg)..."
	sp.CharLimit = 260
	sp.Width = 44

	transformers := registry.List()
	cursor := 0
	if opts.DefaultTransformer != "" {
		for i, t := range transformers {
			if t.ID() == opts.DefaultTransformer {
				cursor = i
				break
			}
		}
	}

	initialMode := modeTransform
	if store != nil && strings.ToLower(strings.TrimSpace(opts.DefaultMode)) != "transform" {
		initialMode = modeHistory
	}

	m := Model{
		ctx:             ctx,
		provider:        provider,
		registry:        registry,
		store:           store,
		transformers:    transformers,
		quitOnEnter:     opts.QuitOnEnter,
		maxHistoryItems: opts.MaxHistoryItems,
		imageCacheDir:   opts.ImageCacheDir,
		mode:            initialMode,
		cursor:          cursor,
		searchInput:     ti,
		editArea:        ea,
		savePathInput:   sp,
		shortcutInput:   newShortcutInput(),
		width:           100,
		height:          28,
	}
	m.recomputePreview()
	return m
}

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.loadClipboardCmd(), m.startWatchCmd()}
	if m.store != nil {
		cmds = append(cmds, m.loadHistoryCmd())
	}
	return tea.Batch(cmds...)
}

func (m Model) startWatchCmd() tea.Cmd {
	return func() tea.Msg {
		if m.provider == nil {
			return nil
		}
		ch, err := m.provider.Watch(m.ctx)
		if err != nil {
			return nil
		}
		return watchStartedMsg{ch: ch}
	}
}

func waitWatchCmd(ch <-chan clipboard.Event) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return nil
		}
		return watchEventMsg{ev: ev, ch: ch}
	}
}

func (m Model) loadClipboardCmd() tea.Cmd {
	return func() tea.Msg {
		if m.provider == nil {
			return clipboardLoadedMsg{err: clipboard.ErrUnavailable}
		}
		text, err := m.provider.ReadText(m.ctx)
		if err == nil {
			if m.store != nil && strings.TrimSpace(text) != "" {
				_, _ = m.store.AddText(text, m.maxHistoryItems)
			}
			return clipboardLoadedMsg{text: text}
		}
		if errors.Is(err, clipboard.ErrEmpty) {
			if pngData, imgErr := m.provider.ReadImage(m.ctx); imgErr == nil && len(pngData) > 0 {
				m.recordImageToStore(pngData)
				return clipboardLoadedMsg{imageLoaded: true, imageBytes: len(pngData)}
			}
		}
		return clipboardLoadedMsg{text: text, err: err}
	}
}

func (m Model) recordImageToStore(pngData []byte) bool {
	if m.store == nil || m.imageCacheDir == "" || len(pngData) == 0 {
		return false
	}
	hash, filePath, w, h, err := storage.SaveImageCache(m.imageCacheDir, pngData)
	if err != nil {
		return false
	}
	_, err = m.store.AddImage(hash, filePath, w, h, len(pngData), m.maxHistoryItems)
	return err == nil
}

func (m Model) saveImageToFileCmd(srcPath, targetPath string) tea.Cmd {
	return func() tea.Msg {
		var pngData []byte
		var err error
		if srcPath != "" {
			pngData, err = os.ReadFile(srcPath)
		} else if m.provider != nil {
			pngData, err = m.provider.ReadImage(m.ctx)
		} else {
			err = clipboard.ErrUnavailable
		}
		if err != nil {
			return imageSavedMsg{path: targetPath, err: err}
		}
		if err := storage.SaveImageFile(targetPath, pngData); err != nil {
			return imageSavedMsg{path: targetPath, err: err}
		}
		return imageSavedMsg{path: targetPath}
	}
}

func (m Model) loadHistoryCmd() tea.Cmd {
	filter := m.historyFilter
	query := m.searchInput.Value()
	return func() tea.Msg {
		if m.store == nil {
			return historyLoadedMsg{}
		}
		entries, err := m.store.List(query)
		if err != nil {
			return historyLoadedMsg{err: err}
		}
		return historyLoadedMsg{entries: filterHistoryEntries(entries, filter)}
	}
}

func filterHistoryEntries(entries []storage.Entry, f historyFilter) []storage.Entry {
	if f == filterAll {
		return entries
	}
	out := make([]storage.Entry, 0, len(entries))
	for _, e := range entries {
		switch f {
		case filterPinned:
			if e.Pinned {
				out = append(out, e)
			}
		case filterText:
			if e.Format == clipboard.FormatText {
				out = append(out, e)
			}
		case filterImage:
			if e.Format == clipboard.FormatImage {
				out = append(out, e)
			}
		}
	}
	return out
}

func (m Model) writeImageCmd(imagePath string, quitOnWrite bool) tea.Cmd {
	return func() tea.Msg {
		if m.provider == nil {
			return writeResultMsg{err: clipboard.ErrUnavailable}
		}
		pngData, err := os.ReadFile(imagePath)
		if err != nil {
			return writeResultMsg{err: fmt.Errorf("讀取快取圖片失敗: %w", err)}
		}
		if err := m.provider.WriteImage(m.ctx, pngData); err != nil {
			return writeResultMsg{err: err}
		}
		return writeResultMsg{text: "[圖片已寫回剪貼簿]", quitOnWrite: quitOnWrite}
	}
}

func (m Model) writeClipboardCmd(text string, quitOnWrite bool) tea.Cmd {
	return func() tea.Msg {
		if m.provider == nil {
			return writeResultMsg{err: clipboard.ErrUnavailable}
		}
		if err := m.provider.WriteText(m.ctx, text); err != nil {
			return writeResultMsg{err: err}
		}
		if m.store != nil && strings.TrimSpace(text) != "" {
			_, _ = m.store.AddText(text, m.maxHistoryItems)
		}
		return writeResultMsg{text: text, quitOnWrite: quitOnWrite}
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
		} else if msg.imageLoaded {
			m.original = ""
			m.hasText = false
			m.statusMsg = fmt.Sprintf("已載入剪貼簿圖片 (%d bytes)", msg.imageBytes)
			m.statusIsErr = false
		} else {
			m.original = msg.text
			m.hasText = true
			m.statusMsg = fmt.Sprintf("已載入剪貼簿 (%d 字元)", utf8.RuneCountInString(msg.text))
			m.statusIsErr = false
		}
		m.previewScroll = 0
		m.recomputePreview()
		if m.store != nil {
			return m, m.loadHistoryCmd()
		}
		return m, nil

	case historyLoadedMsg:
		if msg.err != nil {
			m.statusMsg = fmt.Sprintf("載入歷史失敗: %v", msg.err)
			m.statusIsErr = true
			return m, nil
		}
		m.history = msg.entries
		if m.historyCursor >= len(m.history) {
			m.historyCursor = max(0, len(m.history)-1)
		}
		return m, nil

	case watchStartedMsg:
		return m, waitWatchCmd(msg.ch)

	case watchEventMsg:
		nextCmd := waitWatchCmd(msg.ch)
		if msg.ev.Err == nil && len(msg.ev.Data) > 0 {
			switch msg.ev.Format {
			case clipboard.FormatText:
				text := string(msg.ev.Data)
				if !m.hasText || text != m.original {
					m.original = text
					m.hasText = true
					m.previewScroll = 0
					m.statusMsg = fmt.Sprintf("已自動更新剪貼簿 (%d 字元)", utf8.RuneCountInString(text))
					m.statusIsErr = false
					m.recomputePreview()
					if m.store != nil && strings.TrimSpace(text) != "" {
						_, _ = m.store.AddText(text, m.maxHistoryItems)
						return m, tea.Batch(nextCmd, m.loadHistoryCmd())
					}
				}
			case clipboard.FormatImage:
				if m.recordImageToStore(msg.ev.Data) {
					m.statusMsg = fmt.Sprintf("已自動收集剪貼簿圖片 (%d bytes)", len(msg.ev.Data))
					m.statusIsErr = false
					return m, tea.Batch(nextCmd, m.loadHistoryCmd())
				}
			}
		}
		return m, nextCmd

	case imageSavedMsg:
		if msg.err != nil {
			m.statusMsg = fmt.Sprintf("圖片儲存失敗: %v", msg.err)
			m.statusIsErr = true
		} else {
			m.statusMsg = fmt.Sprintf("圖片已儲存至: %s", msg.path)
			m.statusIsErr = false
		}
		return m, nil

	case ExternalFocusMsg:
		m.statusMsg = "已喚醒視窗並重新讀取剪貼簿"
		m.statusIsErr = false
		return m, m.loadClipboardCmd()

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
		if m.store != nil {
			return m, m.loadHistoryCmd()
		}
		return m, nil

	case shortcutSavedMsg:
		if msg.err != nil {
			m.shortcutErr = msg.err
			return m, nil
		}
		if !msg.remove && !shortcut.SupportsAutoInstall() && msg.res.Message != "" {
			m.shortcutHint = msg.res.Message
			m.shortcutErr = nil
			return m, nil
		}
		m.showShortcut = false
		m.shortcutErr = nil
		m.shortcutHint = ""
		m.statusMsg = msg.res.Message
		m.statusIsErr = false
		return m, nil

	case tea.KeyMsg:
		if m.showShortcut {
			return m.handleShortcutKey(msg)
		}
		if m.savingImage {
			return m.handleSaveImageKey(msg)
		}
		if m.editing {
			return m.handleEditKey(msg)
		}
		if m.searching {
			return m.handleSearchKey(msg)
		}
		return m.handleNormalKey(msg)
	}

	return m, nil
}

func (m Model) handleSaveImageKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.savingImage = false
		m.savePathInput.Blur()
		m.statusMsg = "已取消儲存圖片"
		m.statusIsErr = false
		return m, nil
	case "enter":
		targetPath := strings.TrimSpace(m.savePathInput.Value())
		if targetPath == "" {
			m.statusMsg = "請輸入儲存檔案路徑"
			m.statusIsErr = true
			return m, nil
		}
		m.savingImage = false
		m.savePathInput.Blur()
		src := m.saveSrcPath
		m.saveSrcPath = ""
		m.statusMsg = "正在儲存圖片..."
		m.statusIsErr = false
		return m, m.saveImageToFileCmd(src, targetPath)
	}
	var cmd tea.Cmd
	m.savePathInput, cmd = m.savePathInput.Update(msg)
	return m, cmd
}

func (m Model) handleEditKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.editing = false
		m.editArea.Blur()
		m.statusMsg = "已取消自由編輯"
		m.statusIsErr = false
		return m, nil
	case "ctrl+s":
		text := m.editArea.Value()
		m.editing = false
		m.editArea.Blur()
		m.original = text
		m.hasText = text != ""
		m.recomputePreview()
		return m, m.writeClipboardCmd(text, false)
	}
	var cmd tea.Cmd
	m.editArea, cmd = m.editArea.Update(msg)
	return m, cmd
}

func (m Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.searching = false
		m.searchInput.Blur()
		m.searchInput.SetValue("")
		return m, m.applyFilter()
	case "enter":
		m.searching = false
		m.searchInput.Blur()
		return m, nil
	}

	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	filterCmd := m.applyFilter()
	return m, tea.Batch(cmd, filterCmd)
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
			return m, m.applyFilter()
		}
		return m, tea.Quit
	case "?":
		m.showHelp = !m.showHelp
		return m, nil
	case "tab":
		if m.store == nil {
			m.statusMsg = "目前未啟用歷史儲存"
			m.statusIsErr = false
			return m, nil
		}
		if m.mode == modeHistory {
			return m.switchHistoryToTransform(true)
		}
		m.mode = modeHistory
		return m, m.loadHistoryCmd()
	case "/":
		m.searching = true
		m.searchInput.Focus()
		return m, textinput.Blink
	case "r":
		m.statusMsg = "重新讀取剪貼簿中..."
		m.statusIsErr = false
		return m, m.loadClipboardCmd()
	case "s":
		m.openShortcutModal()
		return m, nil
	case "up", "k":
		m.moveCursor(-1)
		return m, nil
	case "down", "j":
		m.moveCursor(1)
		return m, nil
	case "home", "g":
		m.setCursorStart()
		return m, nil
	case "end", "G":
		m.setCursorEnd()
		return m, nil
	case "enter":
		return m.applySelected(m.quitOnEnter)
	case "y":
		return m.applySelected(false)
	case "Q":
		return m.applySelected(true)
	case "p":
		if m.mode == modeHistory {
			return m.togglePinSelected()
		}
	case "d":
		if m.mode == modeHistory {
			return m.deleteSelectedHistory()
		}
	case "D":
		if m.mode == modeHistory {
			return m.clearUnpinnedHistory()
		}
	case "t":
		if m.mode == modeHistory {
			return m.sendHistoryToTransform()
		}
	case "f":
		if m.mode == modeHistory {
			m.historyFilter = (m.historyFilter + 1) % 4
			m.historyCursor = 0
			m.previewScroll = 0
			m.statusMsg = "篩選: " + m.historyFilter.label()
			m.statusIsErr = false
			return m, m.loadHistoryCmd()
		}
	case "w":
		if m.mode == modeHistory {
			return m.startSaveImage()
		}
	case "pgdown", "ctrl+d":
		m.previewScroll += 5
		return m, nil
	case "pgup", "ctrl+u":
		m.previewScroll = max(0, m.previewScroll-5)
		return m, nil
	case "e":
		if m.mode == modeTransform {
			m.startEditing()
			return m, textarea.Blink
		}
	case " ":
		if m.mode == modeTransform {
			if !m.hasText || m.previewErr != nil {
				return m, nil
			}
			m.original = m.previewText
			m.recomputePreview()
			m.statusMsg = "已將轉換結果設為新編輯基準"
			m.statusIsErr = false
			return m, nil
		}
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		if m.mode == modeHistory {
			idx := int(msg.String()[0] - '1')
			if idx >= 0 && idx < len(m.history) {
				m.historyCursor = idx
				return m.applySelected(m.quitOnEnter)
			}
		}
	}
	return m, nil
}

func (m *Model) startEditing() {
	m.editing = true
	if m.hasText {
		m.editArea.SetValue(m.original)
	} else {
		m.editArea.SetValue("")
	}
	editW := max(24, m.width-max(30, m.width*38/100)-8)
	editH := max(6, m.height-12)
	m.editArea.SetWidth(editW)
	m.editArea.SetHeight(editH)
	m.editArea.Focus()
	m.statusMsg = "進入自由編輯模式（Ctrl+S 儲存並複製，Esc 取消）"
	m.statusIsErr = false
}

func (m Model) startSaveImage() (tea.Model, tea.Cmd) {
	srcPath := ""
	if len(m.history) > 0 && m.historyCursor < len(m.history) {
		entry := m.history[m.historyCursor]
		if entry.Format == clipboard.FormatImage && entry.ImagePath != "" {
			srcPath = entry.ImagePath
		} else if entry.Format != clipboard.FormatImage {
			m.statusMsg = "請先選取圖片項目再儲存檔案"
			m.statusIsErr = true
			return m, nil
		}
	}
	m.savingImage = true
	m.saveSrcPath = srcPath
	m.savePathInput.SetValue(fmt.Sprintf("clipbin_%s.png", time.Now().Format("20060102_150405")))
	m.savePathInput.Focus()
	m.savePathInput.CursorEnd()
	m.statusMsg = "請輸入圖片儲存路徑（Enter 確認，Esc 取消）"
	m.statusIsErr = false
	return m, textinput.Blink
}

func (m *Model) moveCursor(delta int) {
	m.previewScroll = 0
	if m.mode == modeHistory {
		next := m.historyCursor + delta
		if next >= 0 && next < len(m.history) {
			m.historyCursor = next
		}
		return
	}
	next := m.cursor + delta
	if next >= 0 && next < len(m.transformers) {
		m.cursor = next
		m.recomputePreview()
	}
}

func (m *Model) setCursorStart() {
	if m.mode == modeHistory {
		m.historyCursor = 0
		return
	}
	m.cursor = 0
	m.recomputePreview()
}

func (m *Model) setCursorEnd() {
	if m.mode == modeHistory {
		if len(m.history) > 0 {
			m.historyCursor = len(m.history) - 1
		}
		return
	}
	if len(m.transformers) > 0 {
		m.cursor = len(m.transformers) - 1
		m.recomputePreview()
	}
}

func (m Model) applySelected(quitOnWrite bool) (tea.Model, tea.Cmd) {
	if m.mode == modeHistory {
		if len(m.history) == 0 || m.historyCursor >= len(m.history) {
			m.statusMsg = "沒有可選取的歷史項目"
			m.statusIsErr = true
			return m, nil
		}
		entry := m.history[m.historyCursor]
		if entry.Format == clipboard.FormatImage {
			return m, m.writeImageCmd(entry.ImagePath, quitOnWrite)
		}
		return m, m.writeClipboardCmd(entry.Content, quitOnWrite)
	}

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

func (m Model) togglePinSelected() (tea.Model, tea.Cmd) {
	if m.store == nil || len(m.history) == 0 || m.historyCursor >= len(m.history) {
		return m, nil
	}
	entry := m.history[m.historyCursor]
	updated, err := m.store.TogglePin(entry.ID)
	if err != nil {
		m.statusMsg = fmt.Sprintf("釘選失敗: %v", err)
		m.statusIsErr = true
		return m, nil
	}
	if updated.Pinned {
		m.statusMsg = "已釘選項目"
	} else {
		m.statusMsg = "已取消釘選"
	}
	m.statusIsErr = false
	return m, m.loadHistoryCmd()
}

func (m Model) deleteSelectedHistory() (tea.Model, tea.Cmd) {
	if m.store == nil || len(m.history) == 0 || m.historyCursor >= len(m.history) {
		return m, nil
	}
	entry := m.history[m.historyCursor]
	if err := m.store.Delete(entry.ID); err != nil {
		m.statusMsg = fmt.Sprintf("刪除失敗: %v", err)
		m.statusIsErr = true
		return m, nil
	}
	m.statusMsg = "已刪除歷史項目"
	m.statusIsErr = false
	return m, m.loadHistoryCmd()
}

func (m Model) clearUnpinnedHistory() (tea.Model, tea.Cmd) {
	if m.store == nil {
		return m, nil
	}
	count, err := m.store.ClearUnpinned()
	if err != nil {
		m.statusMsg = fmt.Sprintf("清空失敗: %v", err)
		m.statusIsErr = true
		return m, nil
	}
	m.statusMsg = fmt.Sprintf("已清除 %d 筆未釘選紀錄", count)
	m.statusIsErr = false
	return m, m.loadHistoryCmd()
}

func (m Model) sendHistoryToTransform() (tea.Model, tea.Cmd) {
	return m.switchHistoryToTransform(false)
}

func (m Model) switchHistoryToTransform(allowNonText bool) (tea.Model, tea.Cmd) {
	if len(m.history) > 0 && m.historyCursor < len(m.history) {
		entry := m.history[m.historyCursor]
		if entry.Format != clipboard.FormatText {
			if !allowNonText {
				m.statusMsg = "僅文字項目可送入轉換器"
				m.statusIsErr = true
				return m, nil
			}
			m.mode = modeTransform
			m.statusMsg = "圖片項目不支援文字編輯，保留目前文字基準"
			m.statusIsErr = false
			return m, nil
		}
		m.original = entry.Content
		m.hasText = true
		m.recomputePreview()
		m.statusMsg = "已載入選中剪貼簿項目至編輯／轉換"
		m.statusIsErr = false
	} else if !allowNonText {
		return m, nil
	}
	m.mode = modeTransform
	return m, nil
}

func (m *Model) applyFilter() tea.Cmd {
	if m.mode == modeHistory {
		return m.loadHistoryCmd()
	}
	m.transformers = m.registry.Filter(m.searchInput.Value())
	if m.cursor >= len(m.transformers) {
		m.cursor = max(0, len(m.transformers)-1)
	}
	m.recomputePreview()
	return nil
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
	} else if m.showShortcut {
		body = m.renderShortcutPanel(m.width-2, bodyHeight)
	} else if m.width >= 84 {
		leftW := max(30, m.width*38/100)
		rightW := max(30, m.width-leftW-4)
		left := m.renderLeftPanel(leftW, bodyHeight)
		right := m.renderRightPanel(rightW, bodyHeight)
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
	} else {
		topH := max(6, bodyHeight/2)
		botH := max(6, bodyHeight-topH-1)
		top := m.renderLeftPanel(m.width-2, topH)
		bot := m.renderRightPanel(m.width-2, botH)
		body = lipgloss.JoinVertical(lipgloss.Left, top, bot)
	}

	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) renderHeader() string {
	backend := "unknown"
	if m.provider != nil {
		backend = m.provider.Name()
	}
	title := headerStyle.Render("clipbin（可立秉）TUI")

	historyLabel := fmt.Sprintf("1. 剪貼簿 (%d)", len(m.history))
	transformLabel := "2. 編輯/轉換"
	var historyTab, transformTab string
	if m.mode == modeHistory {
		historyTab = activeTabStyle.Render(historyLabel)
		transformTab = inactiveTabStyle.Render(transformLabel + " (Tab)")
	} else {
		if m.store != nil {
			historyTab = inactiveTabStyle.Render(historyLabel + " (Tab)")
		} else {
			historyTab = inactiveTabStyle.Render("剪貼簿 (未啟用)")
		}
		transformTab = activeTabStyle.Render(transformLabel)
	}
	backendBadge := badgeStyle.Render("後端: " + backend)

	status := ""
	if m.statusMsg != "" {
		if m.statusIsErr {
			status = statusErrorStyle.Render("  " + m.statusMsg)
		} else {
			status = statusSuccessStyle.Render("  " + m.statusMsg)
		}
	}

	return lipgloss.JoinHorizontal(lipgloss.Center, title, " ", historyTab, " ", transformTab, " ", backendBadge, status)
}

func (m Model) renderLeftPanel(width, height int) string {
	if m.mode == modeHistory {
		return m.renderHistoryList(width, height)
	}
	return m.renderTransformerList(width, height)
}

func (m Model) renderRightPanel(width, height int) string {
	if m.mode == modeHistory {
		return m.renderHistoryPreview(width, height)
	}
	return m.renderPreviewPanel(width, height)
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
			line := fmt.Sprintf("  %s", t.Name())
			if i == m.cursor {
				line = selectedItemStyle.Width(max(10, width-4)).Render("> " + t.Name())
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

func (m Model) renderHistoryList(width, height int) string {
	var b strings.Builder
	title := "剪貼簿歷史紀錄"
	if m.historyFilter != filterAll {
		title = fmt.Sprintf("%s [%s]", title, m.historyFilter.label())
	}
	b.WriteString(sectionTitleStyle.Render(title))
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
	if m.historyCursor >= maxItems {
		start = m.historyCursor - maxItems + 1
	}
	end := min(len(m.history), start+maxItems)

	if len(m.history) == 0 {
		b.WriteString(mutedStyle.Render("  尚無歷史紀錄"))
	} else {
		for i := start; i < end; i++ {
			e := m.history[i]
			idxPrefix := "  "
			if i < 9 {
				idxPrefix = fmt.Sprintf("%d.", i+1)
			}
			marker := " "
			if e.Pinned {
				marker = "★"
			} else if m.hasText && e.Format == clipboard.FormatText && e.Content == m.original {
				marker = "●"
			}
			prefix := idxPrefix + marker
			label := oneLineSummary(e.Content, max(12, width-9))
			if e.Format == clipboard.FormatImage {
				label = fmt.Sprintf("[圖片 %dx%d]", e.ImageWidth, e.ImageHeight)
			}
			if i == m.historyCursor {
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
	return style.Width(width).Height(height).Render(b.String())
}

func (m Model) renderPreviewPanel(width, height int) string {
	var b strings.Builder

	if m.editing {
		b.WriteString(sectionTitleStyle.Render("自由編輯文字"))
		b.WriteString("  " + mutedStyle.Render("Ctrl+S 儲存並複製 • Esc 取消"))
		b.WriteString("\n\n")
		b.WriteString(m.editArea.View())
		return focusedPanelStyle.Width(width).Height(height).Render(b.String())
	}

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
		b.WriteString(truncatePreviewWithScroll(m.previewText, max(20, width-4), max(3, height/2-2), m.previewScroll))
	}

	return panelStyle.Width(width).Height(height).Render(b.String())
}

func (m Model) renderHistoryPreview(width, height int) string {
	var b strings.Builder
	b.WriteString(sectionTitleStyle.Render("歷史項目詳情"))
	b.WriteByte('\n')

	if m.savingImage {
		b.WriteString(sectionTitleStyle.Render("另存圖片檔案"))
		b.WriteString("  " + mutedStyle.Render("支援 .png / .jpg"))
		b.WriteString("\n\n")
		b.WriteString(m.savePathInput.View())
		b.WriteString("\n\n")
		b.WriteString(mutedStyle.Render("Enter 確認儲存 • Esc 取消"))
		return focusedPanelStyle.Width(width).Height(height).Render(b.String())
	}

	if len(m.history) == 0 || m.historyCursor >= len(m.history) {
		b.WriteString(mutedStyle.Render("(未選取任何項目)"))
		return panelStyle.Width(width).Height(height).Render(b.String())
	}

	e := m.history[m.historyCursor]
	meta := fmt.Sprintf("格式: %s | 使用次數: %d | 釘選: %v | 更新: %s",
		e.Format, e.UseCount, e.Pinned, e.LastUsedAt.Local().Format("2006-01-02 15:04:05"))
	b.WriteString(mutedStyle.Render(meta))
	b.WriteString("\n\n")

	if e.Format == clipboard.FormatImage {
		b.WriteString(fmt.Sprintf("圖片尺寸: %dx%d\n檔案大小: %d bytes\n快取路徑: %s\n\n%s",
			e.ImageWidth, e.ImageHeight, e.ByteSize, e.ImagePath,
			mutedStyle.Render("提示：按 w 可將此圖片另存為檔案")))
	} else {
		b.WriteString(truncatePreviewWithScroll(e.Content, max(20, width-4), max(4, height-6), m.previewScroll))
	}

	return panelStyle.Width(width).Height(height).Render(b.String())
}

func (m Model) renderHelpPanel(width, height int) string {
	help := strings.Join([]string{
		sectionTitleStyle.Render("快捷鍵說明"),
		"",
		"  Tab         在「剪貼簿」與「編輯／轉換」間切換（帶入選中文字）",
		"  ↑ / k       向上移動",
		"  ↓ / j       向下移動",
		"  /           搜尋剪貼簿或轉換器 (Enter 確認, Esc 清除)",
		"  Enter       套用／複製選中項目",
		"  y           套用／複製選中項目並保留畫面",
		"  Q           套用／複製選中項目並退出",
		"  1..9        (剪貼簿) 快速複製對應編號項目",
		"  f           (剪貼簿) 循環切換篩選 (全部/釘選/文字/圖片)",
		"  w           (剪貼簿) 將選中圖片另存為檔案 (.png/.jpg)",
		"  PgUp/PgDn   捲動右側預覽內容",
		"  t           (剪貼簿) 僅文字項目載入編輯／轉換",
		"  p           (剪貼簿) 釘選 / 取消釘選",
		"  d / D       (剪貼簿) 刪除單筆 / 清空未釘選",
		"  e           (編輯/轉換) 進入自由文字編輯模式 (Ctrl+S 儲存)",
		"  Space       (編輯/轉換) 將預覽結果設為新編輯基準（串接轉換）",
		"  r           重新讀取系統剪貼簿",
		"  s           設定全域快速鍵（免背景常駐）",
		"  ?           開啟 / 關閉說明",
		"  q / Esc     退出",
	}, "\n")
	return focusedPanelStyle.Width(width).Height(height).Render(help)
}

func (m Model) renderFooter() string {
	if m.showShortcut {
		return mutedStyle.Render("快速鍵設定: ↑/↓ 選擇 • Enter 確認 • Esc 返回/關閉")
	}
	if m.searching {
		return mutedStyle.Render("搜尋模式: 輸入關鍵字 | Enter 確認 | Esc 取消")
	}
	if m.savingImage {
		return mutedStyle.Render("另存圖片: Enter 確認儲存 • Esc 取消")
	}
	if m.editing {
		return mutedStyle.Render("自由編輯: Ctrl+S 儲存並複製 • Esc 取消")
	}
	if m.mode == modeHistory {
		return mutedStyle.Render("Tab 帶入編輯 • 1-9 快選 • f 篩選 • w 存圖 • Enter 複製 • p 釘選 • d 刪除 • ? 說明 • q 退出")
	}
	return mutedStyle.Render("Tab 回剪貼簿 • e 自由編輯 • Space 串接結果 • Enter 套用 • / 搜尋 • r 重讀 • ? 說明 • q 退出")
}

func oneLineSummary(s string, maxWidth int) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	if s == "" {
		return "(空字串)"
	}
	runes := []rune(s)
	if len(runes) > maxWidth {
		return string(runes[:max(1, maxWidth-1)]) + "…"
	}
	return s
}

func truncatePreview(s string, maxWidth, maxLines int) string {
	return truncatePreviewWithScroll(s, maxWidth, maxLines, 0)
}

func truncatePreviewWithScroll(s string, maxWidth, maxLines, scrollOffset int) string {
	if s == "" {
		return "(空字串)"
	}
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	if scrollOffset < 0 {
		scrollOffset = 0
	}
	if scrollOffset >= len(lines) {
		scrollOffset = max(0, len(lines)-1)
	}
	if scrollOffset > 0 {
		lines = lines[scrollOffset:]
	}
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
	if scrollOffset > 0 {
		lines = append([]string{mutedStyle.Render(fmt.Sprintf("… (已向下捲動 %d 行)", scrollOffset))}, lines...)
	}
	if truncatedLines {
		lines = append(lines, mutedStyle.Render("… (尚有更多行，按 PgDn 捲動)"))
	}
	return strings.Join(lines, "\n")
}
