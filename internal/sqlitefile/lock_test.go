package sqlitefile

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLockAdmitsOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	for range 2 { // the second round proves that release works
		release, err := Lock(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Lock(t.Context(), path); !errors.Is(err, ErrLocked) {
			t.Errorf("second lock: %v", err)
		}
		if err := release(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLockReportsOtherFailures(t *testing.T) {
	dir := t.TempDir()
	text := filepath.Join(dir, "text")
	if err := os.WriteFile(text, []byte("this is not a database, only a long enough text"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{text, filepath.Join(dir, "missing", "x.lock")} {
		if _, err := Lock(t.Context(), path); err == nil || errors.Is(err, ErrLocked) {
			t.Errorf("%s: %v", path, err)
		}
	}
}

const holdLock = "TEST_HOLD_LOCK"

// TestHoldLock is not a test of its own: it is the other program in
// TestCrashLeavesNoLock.
func TestHoldLock(t *testing.T) {
	path := os.Getenv(holdLock)
	if path == "" {
		t.Skip("only runs as a child process")
	}
	if _, err := Lock(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	_, _ = os.Stdout.WriteString("locked\n")
	_, _ = os.Stdin.Read(make([]byte, 1)) // wait to be killed
}

func TestCrashLeavesNoLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestHoldLock$")
	child.Env = append(os.Environ(), holdLock+"="+path)
	if _, err := child.StdinPipe(); err != nil { // stays open until the kill
		t.Fatal(err)
	}
	out, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(out).ReadString('\n')
	_, locked := Lock(t.Context(), path)
	killed := child.Process.Kill()
	_ = child.Wait()
	if line != "locked\n" || !errors.Is(locked, ErrLocked) || killed != nil {
		t.Fatalf("child said %q; lock while it runs: %v; kill: %v", line, locked, killed)
	}
	release, err := Lock(t.Context(), path)
	if err != nil {
		t.Fatalf("after the crash: %v", err)
	}
	if err := release(); err != nil {
		t.Error(err)
	}
}
