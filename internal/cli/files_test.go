package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marcowork2/wa-bridge/internal/archive"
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

func TestMediaStaysInItsFolder(t *testing.T) {
	dir := fill(t)
	a, err := archive.Open(t.Context(), filepath.Join(dir, ArchiveFile))
	if err != nil {
		t.Fatal(err)
	}
	// Both the name of the chat and the ID of the message are hostile.
	evil := archive.Message{ID: "../../../evil", Chat: "3@lid", Sender: "3@lid", PushName: "../..", Text: "[photo]", Raw: []byte("jpg"), Time: time.Unix(0, 0)}
	if err := a.Save(t.Context(), evil); err != nil {
		t.Fatal(err)
	}
	_ = a.Close()

	for _, want := range []string{"saved ", "kept "} { // the second time nothing is overwritten
		got := run(t, dir, &fakeLink{}, "media", "3@lid")
		if got.code != exitOK || !strings.HasPrefix(got.out, want+filepath.Join(dir, "media", "3 lid")) {
			t.Errorf("got %+v, want %s", got, want)
		}
	}
	files, err := filepath.Glob(filepath.Join(dir, "media", "3 lid", "*_evil.jpg"))
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %v, %v", files, err)
	}
	if data, err := os.ReadFile(files[0]); err != nil || string(data) != "jpg" {
		t.Errorf("content = %q, %v", data, err)
	}
}

func TestMediaMistakes(t *testing.T) {
	dir := fill(t)
	for want, args := range map[string][]string{
		"which chat?":     nil,
		"positive number": {"ada", "x"},
		"no chat matches": {"zoe"},
		"no media":        {"ada"},
	} {
		if got := run(t, dir, &fakeLink{}, append([]string{"media"}, args...)...); got.code == exitOK || !strings.Contains(got.err, want) {
			t.Errorf("%s: %+v", want, got)
		}
	}
}
