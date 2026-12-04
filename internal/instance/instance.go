package instance

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// WindowInfo stores platform-specific identifiers for the host terminal window.
type WindowInfo struct {
	HWND        uint64 `json:"hwnd,omitempty"`
	TermProgram string `json:"term_program,omitempty"`
	WindowID    string `json:"window_id,omitempty"`
	PID         int    `json:"pid,omitempty"`
}

// LockInfo is persisted to tui.lock so secondary invocations can locate and focus the active TUI.
type LockInfo struct {
	PID    int        `json:"pid"`
	Addr   string     `json:"addr"`
	Token  string     `json:"token"`
	Window WindowInfo `json:"window"`
}

// Guard holds the active single-instance IPC listener and lock file ownership.
type Guard struct {
	lockPath string
	token    string
	listener net.Listener
	closeMu  sync.Mutex
	closed   bool
}

// DefaultLockPath returns the OS-appropriate cache path for the TUI single-instance lock file.
func DefaultLockPath() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("resolve user cache dir: %w", err)
	}
	return filepath.Join(base, "clipbin", "tui.lock"), nil
}

// TryFocus attempts to notify an existing TUI instance to come to the foreground
// without acquiring a lock or starting an IPC listener.
func TryFocus(lockPath string) bool {
	if lockPath == "" {
		var err error
		lockPath, err = DefaultLockPath()
		if err != nil {
			return false
		}
	}
	if info, ok := readLockInfo(lockPath); ok {
		if trySendFocus(info) {
			_ = FocusWindow(info.PID, info.Window)
			return true
		}
	}
	return false
}

// TryFocusOrAcquire attempts to notify an existing TUI instance to come to the foreground.
// If an active instance responds, it returns (nil, true, nil) so the caller can exit immediately.
// Otherwise it acquires the lock, starts a local IPC listener, and invokes onFocus on future wakeups.
func TryFocusOrAcquire(lockPath string, onFocus func()) (*Guard, bool, error) {
	if lockPath == "" {
		var err error
		lockPath, err = DefaultLockPath()
		if err != nil {
			return nil, false, err
		}
	}

	if TryFocus(lockPath) {
		return nil, true, nil
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, false, fmt.Errorf("start single-instance listener: %w", err)
	}

	token, err := randomToken()
	if err != nil {
		_ = ln.Close()
		return nil, false, err
	}

	win := CaptureWindow()
	info := LockInfo{
		PID:    os.Getpid(),
		Addr:   ln.Addr().String(),
		Token:  token,
		Window: win,
	}

	if err := writeLockInfo(lockPath, info); err != nil {
		_ = ln.Close()
		return nil, false, err
	}

	g := &Guard{
		lockPath: lockPath,
		token:    token,
		listener: ln,
	}
	go g.serve(win, onFocus)
	return g, false, nil
}

// Close stops the IPC listener and removes the lock file if this guard still owns it.
func (g *Guard) Close() error {
	if g == nil {
		return nil
	}
	g.closeMu.Lock()
	if g.closed {
		g.closeMu.Unlock()
		return nil
	}
	g.closed = true
	g.closeMu.Unlock()

	var err error
	if g.listener != nil {
		err = g.listener.Close()
	}
	if current, ok := readLockInfo(g.lockPath); ok && current.Token == g.token {
		_ = os.Remove(g.lockPath)
	}
	return err
}

func (g *Guard) serve(win WindowInfo, onFocus func()) {
	for {
		conn, err := g.listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		go g.handleConn(conn, win, onFocus)
	}
}

func (g *Guard) handleConn(conn net.Conn, win WindowInfo, onFocus func()) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(1 * time.Second))

	reader := bufio.NewReader(conn)
	line, err := reader.ReadString('\n')
	if err != nil {
		return
	}
	parts := strings.Fields(strings.TrimSpace(line))
	if len(parts) != 2 || parts[0] != g.token || parts[1] != "focus" {
		return
	}

	if onFocus != nil {
		onFocus()
	}
	_, _ = conn.Write([]byte("OK\n"))
	go func() {
		_ = FocusWindow(os.Getpid(), win)
	}()
}

func trySendFocus(info LockInfo) bool {
	if info.Addr == "" || info.Token == "" {
		return false
	}
	conn, err := net.DialTimeout("tcp", info.Addr, 300*time.Millisecond)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(800 * time.Millisecond))

	if _, err := fmt.Fprintf(conn, "%s focus\n", info.Token); err != nil {
		return false
	}
	reply, err := bufio.NewReader(conn).ReadString('\n')
	return err == nil && strings.TrimSpace(reply) == "OK"
}

func readLockInfo(path string) (LockInfo, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return LockInfo{}, false
	}
	var info LockInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		return LockInfo{}, false
	}
	return info, info.Addr != "" && info.Token != ""
}

func writeLockInfo(path string, info LockInfo) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create lock dir: %w", err)
	}
	raw, err := json.Marshal(info)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func randomToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate instance token: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
