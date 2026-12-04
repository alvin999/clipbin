package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/alvin999/clipbin/internal/clipboard"
	"github.com/alvin999/clipbin/internal/config"
	"github.com/alvin999/clipbin/internal/shortcut"
	"github.com/alvin999/clipbin/internal/snippets"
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
	modeSnippets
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

type imagePreviewLoadedMsg struct {
	key      string
	rendered string
	err      error
}

type externalOpenResultMsg struct {
	err error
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
	Config             config.Config
	ConfigPath         string
	Snippets           *snippets.Store
	SnippetsPath       string
}

// Model represents the main interactive Bubble Tea state for clipbin.
type Model struct {
	ctx          context.Context
	provider     clipboard.Provider
	registry     *transform.Registry
	store        *storage.Store
	transformers []transform.Transformer
	history      []storage.Entry

	config          config.Config
	configPath      string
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
	helpScroll    int

	showShortcut     bool
	shortcutStep     int
	shortcutOption   int
	shortcutInput    textinput.Model
	shortcutExisting []string
	shortcutHint     string
	shortcutErr      error

	showSettings    bool
	settingsCursor  int
	settingsEditing bool
	settingsInput   textinput.Model
	settingsDraft   config.Config
	settingsErr     error

	snippets           snippets.Store
	snippetsPath       string
	snippetGroupIdx    int
	snippetCursor      int
	showSnippetModal   bool
	snipModalEdit      bool
	snipSrcGroupIdx    int
	snipSrcItemIdx     int
	snipTargetGroupIdx int
	snipModalField     int
	snipTitleInput     textinput.Model
	snipShortcutInput  textinput.Model
	snipTagsInput      textinput.Model
	snipContentArea    textarea.Model
	snipModalErr       error

	showGroupModal   bool
	groupModalCursor int
	groupModalMode   int
	groupNameInput   textinput.Model
	groupModalErr    error

	quickSnipActive bool
	quickSnipInput  textinput.Model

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

	previewZoom         bool
	imageProtocol       imageProtocol
	imageOverlayWriter  io.Writer
	imageOverlayActive  bool
	imagePreviewEnabled bool
	imagePreviewCache   map[string]string
	imagePreviewKey     string
	imagePreviewLoading bool
	imagePreviewText    string
	imagePreviewErr     error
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
	switch strings.ToLower(strings.TrimSpace(opts.DefaultMode)) {
	case "snippets":
		initialMode = modeSnippets
	case "transform":
		initialMode = modeTransform
	default:
		if store != nil {
			initialMode = modeHistory
		}
	}

	snipStore := snippets.Default()
	if opts.Snippets != nil {
		snipStore = *opts.Snippets
	}
	snipGroupIdx := -1
	if len(snipStore.Groups) > 0 {
		snipGroupIdx = 0
	}

	cfg := opts.Config
	if cfg.MaxHistoryItems <= 0 {
		cfg.MaxHistoryItems = opts.MaxHistoryItems
	}
	if cfg.DefaultMode == "" {
		cfg.DefaultMode = opts.DefaultMode
	}
	if cfg.DefaultTransformer == "" {
		cfg.DefaultTransformer = opts.DefaultTransformer
	}
	cfg.QuitOnEnter = opts.QuitOnEnter

	m := Model{
		ctx:             ctx,
		provider:        provider,
		registry:        registry,
		store:           store,
		transformers:    transformers,
		config:          cfg,
		configPath:      opts.ConfigPath,
		quitOnEnter:     opts.QuitOnEnter,
		maxHistoryItems: opts.MaxHistoryItems,
		imageCacheDir:   opts.ImageCacheDir,
		mode:            initialMode,
		cursor:          cursor,
		searchInput:     ti,
		editArea:        ea,
		savePathInput:   sp,
		shortcutInput:   newShortcutInput(),
		settingsInput:   newSettingsInput(),
		snippets:        snipStore,
		snippetsPath:    opts.SnippetsPath,
		snippetGroupIdx: snipGroupIdx,
		snipTitleInput:    newSnippetTitleInput(),
		snipShortcutInput: newSnippetShortcutInput(),
		snipTagsInput:     newSnippetTagsInput(),
		snipContentArea:   newSnippetContentArea(),
		groupNameInput:    newGroupNameInput(),
		quickSnipInput:    newQuickSnipInput(),
		width:               100,
		height:              28,
		imageProtocol:       detectImageProtocol(),
		imageOverlayWriter:  os.Stdout,
		imagePreviewEnabled: true,
		imagePreviewCache:   make(map[string]string),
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
		return m, m.syncImagePreviewCmd()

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
		return m, m.syncImagePreviewCmd()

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

	case imagePreviewLoadedMsg:
		if msg.err == nil && msg.key != "" {
			if m.imagePreviewCache == nil {
				m.imagePreviewCache = make(map[string]string)
			}
			if len(m.imagePreviewCache) >= 32 {
				clear(m.imagePreviewCache)
			}
			m.imagePreviewCache[msg.key] = msg.rendered
		}
		if msg.key == m.imagePreviewKey {
			m.imagePreviewLoading = false
			m.imagePreviewText = msg.rendered
			m.imagePreviewErr = msg.err
			if msg.err == nil && m.imageProtocol.isNativeOverlay() && m.shouldShowNativeOverlay() {
				m.imageOverlayActive = true
				return m, m.flushImageOverlayCmd(msg.rendered)
			}
		}
		return m, nil

	case externalOpenResultMsg:
		if msg.err != nil {
			m.statusMsg = fmt.Sprintf("外部開啟失敗: %v", msg.err)
			m.statusIsErr = true
		} else {
			m.statusMsg = "已以系統預設檢視器開啟圖片"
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
		if m.showSnippetModal {
			return m.handleSnippetModalKey(msg)
		}
		if m.showGroupModal {
			return m.handleGroupModalKey(msg)
		}
		if m.showSettings {
			return m.handleSettingsKey(msg)
		}
		if m.quickSnipActive {
			return m.handleQuickSnipKey(msg)
		}
		if m.showShortcut {
			return m.handleShortcutKey(msg)
		}
		if m.showHelp {
			return m.handleHelpKey(msg)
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

func (m Model) handleHelpKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	items := helpItems()
	visible := helpViewportRows(m.helpBodyHeight(), len(items))
	maxScroll := max(0, len(items)-visible)
	pageStep := max(1, visible-1)

	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Batch(m.clearImageOverlayCmd(), tea.Quit)
	case "esc", "?":
		m.showHelp = false
		m.helpScroll = 0
		return m, m.syncImagePreviewCmd()
	case "up", "k":
		m.helpScroll = max(0, m.helpScroll-1)
	case "down", "j":
		m.helpScroll = min(maxScroll, m.helpScroll+1)
	case "pgup", "ctrl+u":
		m.helpScroll = max(0, m.helpScroll-pageStep)
	case "pgdown", "ctrl+d":
		m.helpScroll = min(maxScroll, m.helpScroll+pageStep)
	case "home", "g":
		m.helpScroll = 0
	case "end", "G":
		m.helpScroll = maxScroll
	}
	return m, nil
}

func (m Model) handleNormalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Batch(m.clearImageOverlayCmd(), tea.Quit)
	case "esc":
		if m.showHelp {
			m.showHelp = false
			return m, m.syncImagePreviewCmd()
		}
		if m.previewZoom {
			m.previewZoom = false
			return m, m.syncImagePreviewCmd()
		}
		if m.searchInput.Value() != "" {
			m.searchInput.SetValue("")
			return m, m.applyFilter()
		}
		return m, tea.Batch(m.clearImageOverlayCmd(), tea.Quit)
	case "?":
		m.showHelp = !m.showHelp
		if m.showHelp {
			m.helpScroll = 0
			return m, m.clearImageOverlayCmd()
		}
		return m, m.syncImagePreviewCmd()
	case "tab":
		m.previewZoom = false
		m.previewScroll = 0
		switch m.mode {
		case modeHistory:
			m.mode = modeSnippets
			m.clampSnippetSelection()
			return m, m.clearImageOverlayCmd()
		case modeSnippets:
			m.mode = modeTransform
			m.recomputePreview()
			return m, nil
		default:
			if m.store != nil {
				m.mode = modeHistory
				return m, m.loadHistoryCmd()
			}
			m.mode = modeSnippets
			m.clampSnippetSelection()
			return m, nil
		}
	case "/":
		m.searching = true
		m.searchInput.Focus()
		return m, textinput.Blink
	case ":":
		m.quickSnipActive = true
		m.quickSnipInput.SetValue("")
		m.quickSnipInput.Focus()
		return m, tea.Batch(m.clearImageOverlayCmd(), textinput.Blink)
	case "r":
		if m.mode == modeSnippets {
			return m.reloadSnippets()
		}
		m.statusMsg = "重新讀取剪貼簿中..."
		m.statusIsErr = false
		return m, m.loadClipboardCmd()
	case "s":
		m.openShortcutModal()
		return m, nil
	case "c":
		m.openSettingsModal()
		return m, m.clearImageOverlayCmd()
	case "left", "h":
		if m.mode == modeSnippets {
			m.switchSnippetGroup(-1)
			return m, nil
		}
	case "right", "l":
		if m.mode == modeSnippets {
			m.switchSnippetGroup(1)
			return m, nil
		}
	case "up", "k":
		m.moveCursor(-1)
		return m, m.syncImagePreviewCmd()
	case "down", "j":
		m.moveCursor(1)
		return m, m.syncImagePreviewCmd()
	case "home", "g":
		m.setCursorStart()
		return m, m.syncImagePreviewCmd()
	case "end", "G":
		m.setCursorEnd()
		return m, m.syncImagePreviewCmd()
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
		if m.mode == modeSnippets {
			return m.deleteSelectedSnippet()
		}
	case "D":
		if m.mode == modeHistory {
			return m.clearUnpinnedHistory()
		}
	case "t":
		if m.mode == modeHistory {
			return m.sendHistoryToTransform()
		}
		if m.mode == modeSnippets {
			return m.sendSnippetToTransform()
		}
	case "S":
		if m.mode == modeHistory {
			if len(m.history) == 0 || m.historyCursor >= len(m.history) {
				return m, nil
			}
			entry := m.history[m.historyCursor]
			if entry.Format != clipboard.FormatText {
				m.statusMsg = "僅文字項目可另存為常用片段"
				m.statusIsErr = true
				return m, nil
			}
			m.openNewSnippetModal(entry.Content)
			return m, tea.Batch(m.clearImageOverlayCmd(), textinput.Blink)
		}
	case "a":
		if m.mode == modeSnippets {
			m.openNewSnippetModal("")
			return m, textinput.Blink
		}
	case "M":
		if m.mode == modeSnippets {
			m.openGroupModal()
			return m, nil
		}
	case "[":
		if m.mode == modeSnippets {
			return m.moveSelectedSnippetOrder(-1)
		}
	case "]":
		if m.mode == modeSnippets {
			return m.moveSelectedSnippetOrder(1)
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
			nextModel, nextCmd := m.startSaveImage()
			nm := nextModel.(Model)
			if nm.savingImage {
				return nm, tea.Batch(nm.clearImageOverlayCmd(), nextCmd)
			}
			return nm, nextCmd
		}
	case "v":
		if m.mode == modeHistory {
			m.imagePreviewEnabled = !m.imagePreviewEnabled
			if m.imagePreviewEnabled {
				m.statusMsg = fmt.Sprintf("已開啟圖片視覺預覽 (%s)", m.imageProtocol.String())
			} else {
				m.statusMsg = "已切換為圖片純資訊檢視"
			}
			m.statusIsErr = false
			return m, m.syncImagePreviewCmd()
		}
	case "m":
		if m.mode == modeHistory {
			clearCmd := m.clearImageOverlayCmd()
			m.imageProtocol = m.imageProtocol.next()
			m.imagePreviewEnabled = true
			m.statusMsg = fmt.Sprintf("圖片預覽模式已切換為: %s", m.imageProtocol.String())
			m.statusIsErr = false
			syncCmd := m.syncImagePreviewCmd()
			if clearCmd != nil {
				return m, tea.Batch(clearCmd, syncCmd)
			}
			return m, syncCmd
		}
	case "z":
		if m.mode == modeHistory {
			m.previewZoom = !m.previewZoom
			m.previewScroll = 0
			if m.previewZoom {
				m.statusMsg = "已開啟全螢幕預覽（按 z 或 Esc 還原）"
			} else {
				m.statusMsg = "已還原雙欄檢視"
			}
			m.statusIsErr = false
			return m, m.syncImagePreviewCmd()
		}
	case "o":
		if m.mode == modeHistory && len(m.history) > 0 && m.historyCursor < len(m.history) {
			e := m.history[m.historyCursor]
			if e.Format != clipboard.FormatImage || e.ImagePath == "" {
				m.statusMsg = "請先選取圖片項目再使用外部檢視器開啟"
				m.statusIsErr = true
				return m, nil
			}
			path := e.ImagePath
			return m, func() tea.Msg {
				return externalOpenResultMsg{err: openFileExternally(path)}
			}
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
		if m.mode == modeSnippets {
			m.openEditSnippetModal()
			return m, textinput.Blink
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
		idx := int(msg.String()[0] - '1')
		if m.mode == modeHistory {
			if idx >= 0 && idx < len(m.history) {
				m.historyCursor = idx
				return m.applySelected(m.quitOnEnter)
			}
		} else if m.mode == modeSnippets {
			return m.applySnippetAt(idx, m.quitOnEnter)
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
	if m.mode == modeSnippets {
		items := m.currentSnippetItems()
		next := m.snippetCursor + delta
		if next >= 0 && next < len(items) {
			m.snippetCursor = next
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
	if m.mode == modeSnippets {
		m.snippetCursor = 0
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
	if m.mode == modeSnippets {
		items := m.currentSnippetItems()
		if len(items) > 0 {
			m.snippetCursor = len(items) - 1
		}
		return
	}
	if len(m.transformers) > 0 {
		m.cursor = len(m.transformers) - 1
		m.recomputePreview()
	}
}

func (m Model) applySelected(quitOnWrite bool) (tea.Model, tea.Cmd) {
	if m.mode == modeSnippets {
		return m.applySnippetAt(m.snippetCursor, quitOnWrite)
	}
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
	if m.mode == modeSnippets {
		m.clampSnippetSelection()
		return nil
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

func (m Model) imagePreviewOriginAndDims() (row, col, cols, rows int) {
	w := m.width
	if w <= 0 {
		w = 100
	}
	h := m.height
	if h <= 0 {
		h = 28
	}
	bodyHeight := max(10, h-4)

	var rightW, rightH int
	switch {
	case m.previewZoom:
		rightW = max(30, w-2)
		rightH = bodyHeight
		// 1-based col: left border (1) + left padding (1) + 1 = 3
		col = 3
		// 1-based row: header (1) + border (1) + title (1) + meta (1) + blank (1) + imgInfo (1) + blank (1) + 1 = 8
		row = 8
	case w >= 84:
		leftW := max(30, w*38/100)
		rightW = max(30, w-leftW-4)
		rightH = bodyHeight
		// left panel outer width (leftW + 2) + space (1) + right border (1) + right padding (1) + 1 = leftW + 6
		col = leftW + 6
		row = 8
	default:
		topH := max(6, bodyHeight/2)
		rightW = max(20, w-2)
		rightH = max(6, bodyHeight-topH-1)
		col = 3
		// header (1) + top panel outer height (topH + 2) + right header lines (5) + 1 = topH + 9
		row = topH + 9
	}

	cols, rows = imagePreviewDims(rightW, rightH)
	return row, col, cols, rows
}

func (m Model) currentImagePreviewDims() (int, int) {
	_, _, cols, rows := m.imagePreviewOriginAndDims()
	return cols, rows
}

func imagePreviewDims(panelW, panelH int) (int, int) {
	cols := max(0, panelW-4)
	rows := max(0, panelH-9)
	return cols, rows
}

func isColorPreviewEnabled() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if strings.EqualFold(os.Getenv("TERM"), "dumb") {
		return false
	}
	return true
}

func (m Model) shouldShowNativeOverlay() bool {
	return m.imagePreviewEnabled &&
		m.mode == modeHistory &&
		!m.showHelp &&
		!m.showShortcut &&
		!m.showSettings &&
		!m.showSnippetModal &&
		!m.showGroupModal &&
		!m.quickSnipActive &&
		!m.savingImage &&
		!m.editing
}

func writeOverlayRectClear(seq *strings.Builder, row, col, cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	blank := strings.Repeat(" ", cols)
	seq.WriteString("\x1b[0m")
	for r := 0; r < rows; r++ {
		fmt.Fprintf(seq, "\x1b[%d;%dH%s", row+r, col, blank)
	}
}

func (m *Model) clearImageOverlayCmd() tea.Cmd {
	if !m.imageOverlayActive {
		return nil
	}
	m.imageOverlayActive = false
	if !m.imageProtocol.isNativeOverlay() || m.imageOverlayWriter == nil {
		return nil
	}
	w := m.imageOverlayWriter
	isKitty := m.imageProtocol == protoKitty
	row, col, cols, rows := m.imagePreviewOriginAndDims()

	var seq strings.Builder
	seq.WriteString("\x1b7")
	if isKitty {
		seq.WriteString(clearKittyGraphicsSequence())
	} else {
		writeOverlayRectClear(&seq, row, col, cols, rows)
	}
	seq.WriteString("\x1b8")
	out := seq.String()
	return func() tea.Msg {
		_, _ = io.WriteString(w, out)
		return nil
	}
}

func (m Model) flushImageOverlayCmd(payload string) tea.Cmd {
	if payload == "" || m.imageOverlayWriter == nil {
		return nil
	}
	row, col, cols, rows := m.imagePreviewOriginAndDims()
	w := m.imageOverlayWriter
	isKitty := m.imageProtocol == protoKitty
	return func() tea.Msg {
		// Allow Bubble Tea's frame renderer to flush View() placeholders first.
		time.Sleep(18 * time.Millisecond)
		var seq strings.Builder
		seq.WriteString("\x1b7")
		if isKitty {
			seq.WriteString(clearKittyGraphicsSequence())
		} else {
			writeOverlayRectClear(&seq, row, col, cols, rows)
		}
		fmt.Fprintf(&seq, "\x1b[%d;%dH", row, col)
		seq.WriteString(payload)
		seq.WriteString("\x1b8")
		_, _ = io.WriteString(w, seq.String())
		return nil
	}
}

func (m *Model) syncImagePreviewCmd() tea.Cmd {
	if !m.shouldShowNativeOverlay() || len(m.history) == 0 || m.historyCursor >= len(m.history) {
		m.imagePreviewKey = ""
		m.imagePreviewLoading = false
		m.imagePreviewText = ""
		m.imagePreviewErr = nil
		return m.clearImageOverlayCmd()
	}
	e := m.history[m.historyCursor]
	if e.Format != clipboard.FormatImage || e.ImagePath == "" {
		m.imagePreviewKey = ""
		m.imagePreviewLoading = false
		m.imagePreviewText = ""
		m.imagePreviewErr = nil
		return m.clearImageOverlayCmd()
	}
	cols, rows := m.currentImagePreviewDims()
	if cols < minImagePreviewCols || rows < minImagePreviewRows {
		m.imagePreviewKey = ""
		m.imagePreviewLoading = false
		m.imagePreviewText = ""
		m.imagePreviewErr = nil
		return m.clearImageOverlayCmd()
	}

	proto := m.imageProtocol
	colorEnabled := proto != protoASCII && isColorPreviewEnabled()
	key := fmt.Sprintf("%s|%s|%dx%d|%t", e.ImagePath, proto.String(), cols, rows, colorEnabled)

	if m.imagePreviewCache != nil {
		if cached, ok := m.imagePreviewCache[key]; ok {
			m.imagePreviewKey = key
			m.imagePreviewLoading = false
			m.imagePreviewText = cached
			m.imagePreviewErr = nil
			if proto.isNativeOverlay() {
				m.imageOverlayActive = true
				return m.flushImageOverlayCmd(cached)
			}
			return m.clearImageOverlayCmd()
		}
	}

	if m.imagePreviewLoading && m.imagePreviewKey == key {
		return nil
	}

	clearCmd := m.clearImageOverlayCmd()
	m.imagePreviewKey = key
	m.imagePreviewLoading = true
	m.imagePreviewText = ""
	m.imagePreviewErr = nil

	path := e.ImagePath
	loadCmd := func() tea.Msg {
		var rendered string
		var err error
		if proto.isNativeOverlay() {
			rendered, err = renderNativeImageOverlayFromFile(path, proto, cols, rows)
		} else {
			rendered, err = renderImagePreviewFromFile(path, cols, rows, colorEnabled)
		}
		return imagePreviewLoadedMsg{
			key:      key,
			rendered: rendered,
			err:      err,
		}
	}
	if clearCmd != nil {
		return tea.Batch(clearCmd, loadCmd)
	}
	return loadCmd
}

func (m Model) View() string {
	if m.width <= 0 {
		m.width = 100
	}
	if m.height <= 0 {
		m.height = 28
	}

	header := lipgloss.NewStyle().MaxWidth(max(1, m.width-1)).Render(m.renderHeader())
	footer := lipgloss.NewStyle().MaxWidth(max(1, m.width-1)).Render(m.renderFooter())
	bodyHeight := max(4, m.height-lipgloss.Height(header)-lipgloss.Height(footer)-2)

	var body string
	if m.showHelp {
		body = m.renderHelpPanel(m.width-2, bodyHeight)
	} else if m.showShortcut {
		body = m.renderShortcutPanel(m.width-2, bodyHeight)
	} else if m.showSettings {
		body = m.renderSettingsPanel(m.width-2, bodyHeight)
	} else if m.showSnippetModal {
		body = m.renderSnippetModalPanel(m.width-2, bodyHeight)
	} else if m.showGroupModal {
		body = m.renderGroupModalPanel(m.width-2, bodyHeight)
	} else if m.previewZoom && m.mode == modeHistory {
		body = m.renderRightPanel(m.width-2, bodyHeight)
	} else if m.width >= 84 {
		leftW := max(30, m.width*38/100)
		rightW := max(30, m.width-leftW-5)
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

	historyLabel := fmt.Sprintf("1.剪貼簿(%d)", len(m.history))
	snippetsLabel := "2.常用片段"
	transformLabel := "3.編輯/轉換"
	var historyTab, snippetsTab, transformTab string
	switch m.mode {
	case modeHistory:
		historyTab = activeTabStyle.Render(historyLabel)
		snippetsTab = inactiveTabStyle.Render(snippetsLabel + " (Tab)")
		transformTab = inactiveTabStyle.Render(transformLabel)
	case modeSnippets:
		if m.store != nil {
			historyTab = inactiveTabStyle.Render(historyLabel)
		} else {
			historyTab = inactiveTabStyle.Render("剪貼簿 (未啟用)")
		}
		snippetsTab = activeTabStyle.Render(snippetsLabel)
		transformTab = inactiveTabStyle.Render(transformLabel + " (Tab)")
	default:
		if m.store != nil {
			historyTab = inactiveTabStyle.Render(historyLabel + " (Tab)")
		} else {
			historyTab = inactiveTabStyle.Render("剪貼簿 (未啟用)")
		}
		snippetsTab = inactiveTabStyle.Render(snippetsLabel)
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

	return lipgloss.JoinHorizontal(lipgloss.Center, title, " ", historyTab, " ", snippetsTab, " ", transformTab, " ", backendBadge, status)
}

func (m Model) renderLeftPanel(width, height int) string {
	if m.mode == modeHistory {
		return m.renderHistoryList(width, height)
	}
	if m.mode == modeSnippets {
		return m.renderSnippetList(width, height)
	}
	return m.renderTransformerList(width, height)
}

func (m Model) renderRightPanel(width, height int) string {
	if m.mode == modeHistory {
		return m.renderHistoryPreview(width, height)
	}
	if m.mode == modeSnippets {
		return m.renderSnippetPreview(width, height)
	}
	return m.renderPreviewPanel(width, height)
}

func (m Model) renderTransformerList(width, height int) string {
	var b strings.Builder
	b.WriteString(sectionTitleStyle.Render("轉換器清單"))
	b.WriteByte('\n')

	headerLines := 1
	if m.searching {
		b.WriteString(m.searchInput.View())
		b.WriteByte('\n')
		headerLines++
	} else if q := m.searchInput.Value(); q != "" {
		b.WriteString(mutedStyle.Render("篩選: " + q + " (按 Esc 清除)"))
		b.WriteByte('\n')
		headerLines++
	}

	maxItems := max(1, height-headerLines-2)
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
			if i == m.cursor {
				line := truncateByWidth("> "+t.Name(), max(8, width-4))
				b.WriteString(selectedItemStyle.Width(max(10, width-4)).Render(line))
			} else {
				line := truncateByWidth("  "+t.Name(), max(8, width-4))
				b.WriteString(normalItemStyle.Render(line))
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

func (m Model) renderHistoryList(width, height int) string {
	var b strings.Builder
	title := "剪貼簿歷史紀錄"
	if m.historyFilter != filterAll {
		title = fmt.Sprintf("%s [%s]", title, m.historyFilter.label())
	}
	b.WriteString(sectionTitleStyle.Render(title))
	b.WriteByte('\n')

	headerLines := 1
	if m.searching {
		b.WriteString(m.searchInput.View())
		b.WriteByte('\n')
		headerLines++
	} else if q := m.searchInput.Value(); q != "" {
		b.WriteString(mutedStyle.Render("篩選: " + q + " (按 Esc 清除)"))
		b.WriteByte('\n')
		headerLines++
	}

	maxItems := max(1, height-headerLines-2)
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
			labelMaxW := max(8, width-4-lipgloss.Width(prefix))
			label := oneLineSummary(e.Content, labelMaxW)
			if e.Format == clipboard.FormatImage {
				label = truncateByWidth(fmt.Sprintf("[圖片 %dx%d]", e.ImageWidth, e.ImageHeight), labelMaxW)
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
	return style.Width(width).Height(height).MaxHeight(height + 2).Render(b.String())
}

func (m Model) renderPreviewPanel(width, height int) string {
	var b strings.Builder

	if m.editing {
		b.WriteString(sectionTitleStyle.Render("自由編輯文字"))
		b.WriteString("  " + mutedStyle.Render("Ctrl+S 儲存並複製 • Esc 取消"))
		b.WriteString("\n\n")
		b.WriteString(m.editArea.View())
		return focusedPanelStyle.Width(width).Height(height).MaxHeight(height + 2).Render(b.String())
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

	return panelStyle.Width(width).Height(height).MaxHeight(height + 2).Render(b.String())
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
		return focusedPanelStyle.Width(width).Height(height).MaxHeight(height + 2).Render(b.String())
	}

	if len(m.history) == 0 || m.historyCursor >= len(m.history) {
		b.WriteString(mutedStyle.Render("(未選取任何項目)"))
		return panelStyle.Width(width).Height(height).MaxHeight(height + 2).Render(b.String())
	}

	e := m.history[m.historyCursor]
	meta := fmt.Sprintf("格式: %s | 使用次數: %d | 釘選: %v | 更新: %s",
		e.Format, e.UseCount, e.Pinned, e.LastUsedAt.Local().Format("2006-01-02 15:04:05"))
	b.WriteString(mutedStyle.Render(meta))
	b.WriteString("\n\n")

	if e.Format == clipboard.FormatImage {
		imgInfo := fmt.Sprintf("尺寸: %dx%d | 大小: %d bytes | 模式: %s", e.ImageWidth, e.ImageHeight, e.ByteSize, m.imageProtocol.String())
		b.WriteString(imgInfo)
		b.WriteString("\n")

		cols, rows := imagePreviewDims(width, height)
		hintLine := "提示：z 全螢幕 • m 切換模式 • o 外部開啟 • v 資訊 • w 另存"
		switch {
		case !m.imagePreviewEnabled:
			b.WriteString(fmt.Sprintf("快取路徑: %s\n\n%s",
				e.ImagePath,
				mutedStyle.Render("提示：v 開啟視覺預覽 • z 全螢幕 • o 外部開啟 • w 另存")))
		case cols < minImagePreviewCols || rows < minImagePreviewRows:
			b.WriteString(fmt.Sprintf("快取路徑: %s\n\n%s",
				e.ImagePath,
				mutedStyle.Render("（空間不足以顯示預覽 • 按 z 全螢幕或 o 外部開啟）")))
		case m.imagePreviewLoading:
			b.WriteString("\n")
			b.WriteString(mutedStyle.Render("(正在產生圖片預覽...)"))
			b.WriteString("\n\n")
			b.WriteString(mutedStyle.Render(hintLine))
		case m.imagePreviewErr != nil:
			b.WriteString(fmt.Sprintf("快取路徑: %s\n", e.ImagePath))
			b.WriteString(statusWarnStyle.Render(fmt.Sprintf("預覽載入失敗: %v", m.imagePreviewErr)))
			b.WriteString("\n\n")
			b.WriteString(mutedStyle.Render(hintLine))
		case m.imagePreviewText != "":
			b.WriteString("\n")
			if m.imageProtocol.isNativeOverlay() {
				if rows > 1 {
					b.WriteString(strings.Repeat("\n", rows-1))
				}
			} else {
				b.WriteString(m.imagePreviewText)
			}
			b.WriteString("\n\n")
			b.WriteString(mutedStyle.Render(hintLine))
		default:
			b.WriteString(fmt.Sprintf("快取路徑: %s\n\n%s",
				e.ImagePath,
				mutedStyle.Render(hintLine)))
		}
	} else {
		b.WriteString(truncatePreviewWithScroll(e.Content, max(20, width-4), max(4, height-6), m.previewScroll))
	}

	return panelStyle.Width(width).Height(height).MaxHeight(height + 2).Render(b.String())
}

func helpItems() []string {
	return []string{
		"  Tab         循環切換「剪貼簿 → 常用片段 → 編輯／轉換」",
		"  ↑ / k       向上移動",
		"  ↓ / j       向下移動",
		"  ← / →       (常用片段) 切換上／下一個群組",
		"  /           搜尋剪貼簿、常用片段或轉換器 (Enter 確認, Esc 清除)",
		"  :           任意分頁快速輸入片段短碼並複製 (Enter 確認, Esc 取消)",
		"  Enter       套用／複製選中項目",
		"  y           套用／複製選中項目並保留畫面",
		"  Q           套用／複製選中項目並退出",
		"  1..9        (剪貼簿 / 常用片段) 快速複製對應編號項目",
		"  f           (剪貼簿) 循環切換篩選 (全部/釘選/文字/圖片)",
		"  w           (剪貼簿) 將選中圖片另存為檔案 (.png/.jpg)",
		"  v           (剪貼簿) 切換圖片視覺預覽 / 純資訊檢視",
		"  m           (剪貼簿) 循環切換圖片渲染模式 (sixel/iterm2/kitty/halfblock/ascii)",
		"  z           (剪貼簿) 切換全螢幕放大預覽",
		"  o           (剪貼簿) 以系統預設圖片檢視器開啟原圖",
		"  PgUp/PgDn   捲動右側預覽內容",
		"  S           (剪貼簿) 將選中文字另存為常用片段",
		"  a / e / d   (常用片段) 新增 / 編輯 / 刪除片段",
		"  [ / ]       (常用片段) 上下調整 1–9 排序順位",
		"  M           (常用片段) 管理群組（新增/改名/刪除）",
		"  t           (剪貼簿 / 常用片段) 載入編輯／轉換器",
		"  p           (剪貼簿) 釘選 / 取消釘選",
		"  d / D       (剪貼簿) 刪除單筆 / 清空未釘選",
		"  e           (編輯/轉換) 進入自由文字編輯模式 (Ctrl+S 儲存)",
		"  Space       (編輯/轉換) 將預覽結果設為新編輯基準（串接轉換）",
		"  r           重新讀取系統剪貼簿",
		"  s           設定全域快速鍵（免背景常駐）",
		"  c           開啟偏好設定（儲存至 config.toml）",
		"  ?           開啟 / 關閉說明",
		"  q / Esc     退出",
	}
}

func (m Model) helpBodyHeight() int {
	h := m.height
	if h <= 0 {
		h = 28
	}
	w := m.width
	if w <= 0 {
		w = 100
	}
	header := lipgloss.NewStyle().MaxWidth(max(1, w-1)).Render(m.renderHeader())
	footer := lipgloss.NewStyle().MaxWidth(max(1, w-1)).Render(m.renderFooter())
	return max(4, h-lipgloss.Height(header)-lipgloss.Height(footer)-2)
}

func helpViewportRows(panelHeight, totalItems int) int {
	contentHeight := max(1, panelHeight-2)
	if totalItems <= contentHeight || contentHeight < 2 {
		return contentHeight
	}
	return contentHeight - 1
}

func (m Model) renderHelpPanel(width, height int) string {
	items := helpItems()
	contentWidth := max(1, width-4)
	visibleRows := helpViewportRows(height, len(items))
	maxScroll := max(0, len(items)-visibleRows)
	offset := min(max(m.helpScroll, 0), maxScroll)
	end := min(len(items), offset+visibleRows)

	lines := make([]string, 0, visibleRows+3)
	lines = append(lines, sectionTitleStyle.Render("快捷鍵說明"), "")
	for _, item := range items[offset:end] {
		lines = append(lines, truncateByWidth(item, contentWidth))
	}
	if len(items) > visibleRows {
		lines = append(lines, mutedStyle.Render(truncateByWidth(
			fmt.Sprintf("… 第 %d–%d / %d 行（↑/↓ 捲動，PgUp/PgDn 翻頁）", offset+1, end, len(items)),
			contentWidth,
		)))
	}

	return focusedPanelStyle.Width(width).Height(height).MaxHeight(height + 2).Render(strings.Join(lines, "\n"))
}

func (m Model) renderFooter() string {
	if m.showHelp {
		return mutedStyle.Render("說明頁: ↑/↓ 或 j/k 上下移動 • PgUp/PgDn 翻頁 • Home/End 頂/底 • Esc/? 關閉 • q 退出")
	}
	if m.showSnippetModal {
		return mutedStyle.Render("片段表單: Tab 切換欄位 • Ctrl+S 儲存 • Esc 取消")
	}
	if m.showGroupModal {
		return mutedStyle.Render("群組管理: Enter 切換群組 • a 新增 • e 改名 • d 刪除 • Esc 關閉")
	}
	if m.quickSnipActive {
		return sectionTitleStyle.Render("快速短碼 :") + " " + m.quickSnipInput.View() + "  " + mutedStyle.Render("(Enter 複製 • Esc 取消)")
	}
	if m.showSettings {
		return mutedStyle.Render("偏好設定: ↑/↓ 選擇 • ←/→ 或 Enter 修改 • Ctrl+S 儲存 • Esc 關閉")
	}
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
		return mutedStyle.Render("Tab 常用片段 • 1-9 快選 • S 存為片段 • f 篩選 • p 釘選 • d 刪除 • ? 說明 • q 退出")
	}
	if m.mode == modeSnippets {
		return mutedStyle.Render("Tab 編輯轉換 • ←/→ 切換群組 • 1-9 秒複製 • a 新增 • e 編輯 • [/] 調序 • M 群組 • ? 說明 • q 退出")
	}
	return mutedStyle.Render("Tab 回剪貼簿 • e 自由編輯 • Space 串接結果 • Enter 套用 • / 搜尋 • r 重讀 • ? 說明 • q 退出")
}

// truncateByWidth truncates s to fit within maxWidth terminal columns.
func truncateByWidth(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	const ellipsis = "…"
	ellipsisWidth := lipgloss.Width(ellipsis)
	if maxWidth <= ellipsisWidth {
		return ellipsis
	}
	limit := maxWidth - ellipsisWidth
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw > limit {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String() + ellipsis
}

func oneLineSummary(s string, maxWidth int) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	if s == "" {
		return "(空字串)"
	}
	return truncateByWidth(s, maxWidth)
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
		lines[i] = truncateByWidth(line, maxWidth)
	}
	if scrollOffset > 0 {
		lines = append([]string{mutedStyle.Render(fmt.Sprintf("… (已向下捲動 %d 行)", scrollOffset))}, lines...)
	}
	if truncatedLines {
		lines = append(lines, mutedStyle.Render("… (尚有更多行，按 PgDn 捲動)"))
	}
	return strings.Join(lines, "\n")
}
