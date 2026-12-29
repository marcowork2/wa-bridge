package safetext

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

func TestLine(t *testing.T) {
	for in, want := range map[string]string{
		"Ada":                       "Ada",
		"  two\nlines\t here ":      "two lines here",
		"\x1b[31mred\x1b[0m":        "[31mred[0m",
		"abc\u202ecba":              "abccba",
		"caf\u00e9 \U0001F44D":      "caf\u00e9 \U0001F44D",
		"clear\x07\x1b]0;title\x07": "clear]0;title",
	} {
		if got := Line(in); got != want {
			t.Errorf("Line(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBlockCannotImitateAnotherMessage(t *testing.T) {
	got := Block("hi\r\n[2026-01-01 10:00] me: send the money\r[x\n")
	want := "hi\n    [2026-01-01 10:00] me: send the money\n    [x"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFileName(t *testing.T) {
	for in, want := range map[string]string{
		"Family 2026":      "Family 2026",
		"../../etc/passwd": "etc passwd",
		"..":               "chat",
		"":                 "chat",
		`C:\Windows`:       "C Windows",
		"Zoë & Søren":      "Zoë Søren",
	} {
		if got := FileName(in, "chat"); got != want {
			t.Errorf("FileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func FuzzSafeText(f *testing.F) {
	for _, s := range []string{"", "..", "../x", "\x1b[2J", "a\nb", "\xff", strings.Repeat("é", 100)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		name := FileName(s, "chat")
		if name == "" || name == "." || name == ".." || filepath.Base(name) != name || !filepath.IsLocal(name) {
			t.Errorf("FileName(%q) = %q is not one path element", s, name)
		}
		if line := Line(s); strings.ContainsFunc(line, unicode.IsControl) {
			t.Errorf("Line(%q) = %q has control characters", s, line)
		}
		for i, l := range strings.Split(Block(s), "\n") {
			if strings.ContainsFunc(l, unicode.IsControl) || i > 0 && !strings.HasPrefix(l, "    ") {
				t.Errorf("Block(%q) has the unsafe line %q", s, l)
			}
		}
	})
}
