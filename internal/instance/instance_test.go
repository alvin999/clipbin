package instance

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestTryFocusOrAcquireAndStaleLock(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "tui.lock")

	var focusCount atomic.Int32
	guard, focused, err := TryFocusOrAcquire(lockPath, func() {
		focusCount.Add(1)
	})
	if err != nil {
		t.Fatalf("first TryFocusOrAcquire failed: %v", err)
	}
	if focused || guard == nil {
		t.Fatalf("expected first instance to acquire lock, got focused=%v guard=%v", focused, guard)
	}

	// Second invocation should signal the active instance instead of acquiring a new lock.
	secondGuard, secondFocused, err := TryFocusOrAcquire(lockPath, nil)
	if err != nil {
		_ = guard.Close()
		t.Fatalf("second TryFocusOrAcquire failed: %v", err)
	}
	if !secondFocused || secondGuard != nil {
		_ = guard.Close()
		t.Fatalf("expected second instance to focus existing one, got focused=%v guard=%v", secondFocused, secondGuard)
	}

	deadline := time.Now().Add(1 * time.Second)
	for focusCount.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if focusCount.Load() != 1 {
		_ = guard.Close()
		t.Fatalf("expected onFocus callback once, got %d", focusCount.Load())
	}

	if err := guard.Close(); err != nil {
		t.Fatalf("guard.Close failed: %v", err)
	}
	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Fatalf("expected lock file to be removed after Close, got err=%v", err)
	}

	// Write a stale lock file pointing to a closed/unreachable port and verify takeover.
	if err := writeLockInfo(lockPath, LockInfo{PID: 999999, Addr: "127.0.0.1:1", Token: "stale"}); err != nil {
		t.Fatalf("writeLockInfo stale failed: %v", err)
	}
	recoveredGuard, recoveredFocused, err := TryFocusOrAcquire(lockPath, nil)
	if err != nil {
		t.Fatalf("stale lock takeover failed: %v", err)
	}
	if recoveredFocused || recoveredGuard == nil {
		t.Fatalf("expected stale lock takeover to acquire lock, got focused=%v", recoveredFocused)
	}
	_ = recoveredGuard.Close()
}
