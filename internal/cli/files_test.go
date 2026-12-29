package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSendFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.txt")
	if err := os.WriteFile(path, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := &fakeLink{}
	got := run(t, t.TempDir(), link, "sendfile", "+31600000001", path, "for", "you")
	if got.code != exitOK || got.out != "sent report.txt to 31600000001@s.whatsapp.net, id ID2\n" ||
		len(link.calls) != 1 || link.calls[0] != "file 31600000001 report.txt for you data" {
		t.Errorf("got %+v, calls %q", got, link.calls)
	}
	link = &fakeLink{err: errBroken}
	if got := run(t, t.TempDir(), link, "sendfile", "+31600000001", path); got.code != exitFailure {
		t.Errorf("after a failure: %+v", got)
	}
}

func TestSendFileRefusesBeforeConnecting(t *testing.T) {
	dir := t.TempDir()
	empty, large, good := filepath.Join(dir, "empty"), filepath.Join(dir, "large"), filepath.Join(dir, "good")
	for path, size := range map[string]int64{empty: 0, large: maxFile + 1, good: 1} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(path, size); err != nil { // a sparse file takes no space
			t.Fatal(err)
		}
	}
	for want, args := range map[string][]string{
		"which file?":     {"+31600000001"},
		"empty":           {"+31600000001", empty},
		"limit is 100 MB": {"+31600000001", large},
		"is not a file":   {"+31600000001", dir},
		"not a recipient": {"Ada", good},
		"missing":         {"+31600000001", filepath.Join(dir, "missing")},
	} {
		link := &fakeLink{}
		if got := run(t, t.TempDir(), link, append([]string{"sendfile"}, args...)...); got.code == exitOK || !strings.Contains(got.err, want) || len(link.calls) != 0 {
			t.Errorf("%s: %+v, calls %q", want, got, link.calls)
		}
	}
}
