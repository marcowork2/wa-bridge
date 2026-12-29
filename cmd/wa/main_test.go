package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"version"}, &out, &errOut); code != 0 || out.String() != "dev\n" {
		t.Errorf("got %d, %q, %q", code, out.String(), errOut.String())
	}
}

func TestDataDir(t *testing.T) {
	t.Setenv("WA_DIR", "/somewhere")
	if dir, err := dataDir(); err != nil || dir != "/somewhere" {
		t.Errorf("got %q, %v", dir, err)
	}
	t.Setenv("WA_DIR", "")
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(name, home)
	}
	if dir, err := dataDir(); err != nil || filepath.Base(dir) != "wa-bridge" || !strings.HasPrefix(dir, home) {
		t.Errorf("got %q, %v", dir, err)
	}
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(name, "")
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"version"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "WA_DIR") {
		t.Errorf("without a home: %d, %q", code, errOut.String())
	}
}
