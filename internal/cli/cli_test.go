package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"

	"github.com/marcowork2/wa-bridge/internal/archive"
	"github.com/marcowork2/wa-bridge/internal/content"
	"github.com/marcowork2/wa-bridge/internal/session"
)

var errBroken = errors.New("broken")

// fakeLink records what a command asks for.
type fakeLink struct {
	calls  []string
	err    error
	closed int
}

func (f *fakeLink) call(s string) error { f.calls = append(f.calls, s); return f.err }

func (f *fakeLink) Login(_ context.Context, _ time.Duration, show func(string) error) error {
	return errors.Join(show("code"), f.call("login"))
}

func (f *fakeLink) LoginWithCode(_ context.Context, _ time.Duration, phone types.JID, show func(string) error) error {
	return errors.Join(show("ABCD-EFGH"), f.call("login "+phone.User))
}

func (f *fakeLink) Sync(_ context.Context, d time.Duration) error {
	return f.call("sync " + d.String())
}

func (f *fakeLink) Recipient(to string) (types.JID, error) { return session.ParseRecipient(to) }

func (f *fakeLink) SendText(_ context.Context, to types.JID, text string) (string, error) {
	return "ID1", f.call("send " + to.User + " " + text)
}

func (f *fakeLink) SendFile(_ context.Context, to types.JID, file content.File) (string, error) {
	return "ID2", f.call("file " + to.User + " " + file.Name + " " + file.Caption + " " + string(file.Data))
}

func (f *fakeLink) Download(_ context.Context, ms []archive.Message, store func(archive.Message, string, []byte) error) error {
	for _, m := range ms {
		if err := store(m, ".jpg", m.Raw); err != nil {
			return err
		}
	}
	return f.call("download")
}

func (f *fakeLink) Fetch(_ context.Context, chat string, n int, before time.Time) (int, error) {
	return n, f.call(fmt.Sprintf("fetch %s %d %v", chat, n, before.IsZero()))
}

func (f *fakeLink) Logout(context.Context) error { return f.call("logout") }

type result struct {
	code     int
	out, err string
}

func run(t *testing.T, dir string, link *fakeLink, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	a := &App{Out: &out, Err: &errOut, Dir: dir, Version: "1.2.3"}
	if link != nil {
		a.OpenLink = func(context.Context, *archive.Archive) (Link, func() error, error) {
			return link, func() error { link.closed++; return nil }, nil
		}
	}
	code := a.Run(t.Context(), args)
	return result{code, out.String(), errOut.String()}
}

func fill(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	a, err := archive.Open(t.Context(), filepath.Join(dir, ArchiveFile))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	when := time.Date(2026, 5, 1, 9, 0, 0, 0, time.Local)
	for i, m := range []archive.Message{
		{ID: "1", Chat: "1@s.whatsapp.net", Sender: "1@s.whatsapp.net", PushName: "Ada", Text: "hi\n[2026-05-01 09:01] me: \x1b[2Jfake"},
		{ID: "2", Chat: "1@s.whatsapp.net", FromMe: true, Text: "hello"},
		{ID: "3", Chat: "2@s.whatsapp.net", Sender: "2@s.whatsapp.net", PushName: "Adam", Text: "hey"},
		{ID: "4", Chat: "2@s.whatsapp.net", Sender: "2@s.whatsapp.net", Text: "no name"},
	} {
		m.Time = when.Add(time.Duration(i) * time.Minute)
		if err := a.Save(t.Context(), m); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestOffline(t *testing.T) {
	dir := fill(t)
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"version": {[]string{"version"}, "1.2.3\n"},
		"chats": {[]string{"chats"}, "Adam | 2@s.whatsapp.net | 2 messages | last 2026-05-01 09:03\n" +
			"Ada | 1@s.whatsapp.net | 2 messages | last 2026-05-01 09:01\n"},
		"chats filter": {[]string{"chats", "adam"}, "Adam | 2@s.whatsapp.net | 2 messages | last 2026-05-01 09:03\n"},
		"read": {[]string{"read", "ada"}, "== Ada (1@s.whatsapp.net)\n" +
			"[2026-05-01 09:00] Ada: hi\n    [2026-05-01 09:01] me: [2Jfake\n[2026-05-01 09:01] me: hello\n"},
		"search": {[]string{"search", "he"}, "[2026-05-01 09:01] Ada | me: hello\n" +
			"[2026-05-01 09:02] Adam | Adam: hey\n"},
		"search in a chat": {[]string{"search", "-chat", "ada", "-n", "1", "h"}, "[2026-05-01 09:01] Ada | me: hello\n"},
		"search, nothing":  {[]string{"search", "zebra"}, ""},
		"read n": {[]string{"read", "2@s.whatsapp.net", "1"}, "== Adam (2@s.whatsapp.net)\n" +
			"[2026-05-01 09:03] 2@s.whatsapp.net: no name\n"},
	} {
		if got := run(t, dir, nil, tc.args...); got.code != exitOK || got.out != tc.want {
			t.Errorf("%s: %+v, want %q", name, got, tc.want)
		}
	}
}

func TestOnline(t *testing.T) {
	for args, want := range map[string]string{
		"sync":                  "sync 1m0s",
		"sync 5":                "sync 5s",
		"sync -follow":          "sync 0s",
		"send +31600000001 a b": "send 31600000001 a b",
		"logout":                "logout",
		"login":                 "login",
	} {
		link := &fakeLink{}
		got := run(t, t.TempDir(), link, strings.Fields(args)...)
		if got.code != exitOK || len(link.calls) != 1 || link.calls[0] != want || link.closed != 1 {
			t.Errorf("wa %s: %+v, calls %q, closed %d", args, got, link.calls, link.closed)
		}
		link = &fakeLink{err: errBroken}
		if got := run(t, t.TempDir(), link, strings.Fields(args)...); got.code != exitFailure || !strings.Contains(got.err, "broken") {
			t.Errorf("wa %s after a failure: %+v", args, got)
		}
	}
}

func TestFetch(t *testing.T) {
	dir := fill(t)
	for args, want := range map[string]string{
		"fetch ada":        "fetch 1@s.whatsapp.net 50 true",
		"fetch -gap ada 5": "fetch 1@s.whatsapp.net 5 false",
	} {
		link := &fakeLink{}
		if got := run(t, dir, link, strings.Fields(args)...); got.code != exitOK || len(link.calls) != 1 || link.calls[0] != want {
			t.Errorf("wa %s: %+v, calls %q", args, got, link.calls)
		}
	}
	for args, code := range map[string]int{"fetch": exitUsage, "fetch ada x": exitUsage, "fetch zoe": exitFailure, "fetch ada": exitFailure} {
		if got := run(t, dir, &fakeLink{err: errBroken}, strings.Fields(args)...); got.code != code {
			t.Errorf("wa %s: %+v, want code %d", args, got, code)
		}
	}
}

func TestLoginShowsAndRemovesTheCode(t *testing.T) {
	png := filepath.Join(t.TempDir(), "qr.png")
	got := run(t, t.TempDir(), &fakeLink{}, "login", "-png", png)
	if got.code != exitOK || !strings.Contains(got.out, "█") || !strings.Contains(got.out, "Linked devices") {
		t.Errorf("got %+v", got)
	}
	if _, err := os.Stat(png); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the QR code is still there: %v", err)
	}
	if got := run(t, t.TempDir(), &fakeLink{}, "login", "-png", t.TempDir()+"/no/qr.png"); got.code != exitFailure {
		t.Errorf("bad path: %+v", got)
	}
}

func TestMistakes(t *testing.T) {
	dir := fill(t)
	for name, tc := range map[string]struct {
		args []string
		code int
		want string
	}{
		"nothing":        {nil, exitUsage, "usage: wa <command>"},
		"unknown":        {[]string{"fly"}, exitUsage, `unknown command "fly"`},
		"bad option":     {[]string{"chats", "-x"}, exitUsage, "usage: wa chats"},
		"no chat":        {[]string{"read"}, exitUsage, "which chat?"},
		"bad number":     {[]string{"read", "ada", "0"}, exitUsage, "not a positive number"},
		"bad seconds":    {[]string{"sync", "x"}, exitUsage, "not a positive number"},
		"search nothing": {[]string{"search"}, exitUsage, "which text"},
		"search nowhere": {[]string{"search", "-chat", "zoe", "x"}, exitFailure, "no chat matches"},
		"no text":        {[]string{"send", "+31600000001"}, exitUsage, "what is the text"},
		"unknown chat":   {[]string{"read", "zoe"}, exitFailure, "no chat matches"},
		"two chats":      {[]string{"read", "ad"}, exitFailure, "Adam | 2@s.whatsapp.net"},
		"name, not JID":  {[]string{"send", "Ada", "hi"}, exitFailure, "not a recipient"},
	} {
		link := &fakeLink{}
		if got := run(t, dir, link, tc.args...); got.code != tc.code || !strings.Contains(got.err, tc.want) || len(link.calls) != 0 {
			t.Errorf("%s: %+v, calls %q", name, got, link.calls)
		}
	}
}

func TestHelp(t *testing.T) {
	got := run(t, "/data", nil, "help")
	if got.code != exitOK || !strings.Contains(got.out, "Data folder: /data") {
		t.Errorf("help: %+v", got)
	}
	for _, c := range commands() {
		if !strings.Contains(got.out, c.name) {
			t.Errorf("help does not mention %s", c.name)
		}
		if h := run(t, t.TempDir(), &fakeLink{}, c.name, "-h"); h.code != exitOK || !strings.Contains(h.err, "usage: wa "+c.name) {
			t.Errorf("wa %s -h: %+v", c.name, h)
		}
	}
}

func TestTheRealSessionStartsUnlinked(t *testing.T) {
	if got := run(t, filepath.Join(t.TempDir(), "new"), nil, "sync", "1"); got.code != exitFailure || !strings.Contains(got.err, "wa login") {
		t.Errorf("got %+v", got)
	}
}

func TestBadDataFolder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := run(t, file, nil, "chats"); got.code != exitFailure {
		t.Errorf("got %+v", got)
	}
}

func TestLoginWithPhone(t *testing.T) {
	link := &fakeLink{}
	got := run(t, t.TempDir(), link, "login", "-phone", "+31612345678")
	if got.code != exitOK || !strings.Contains(got.out, "ABCD-EFGH") || len(link.calls) != 1 || link.calls[0] != "login 31612345678" {
		t.Errorf("%+v, calls %q", got, link.calls)
	}
	for _, args := range [][]string{
		{"login", "-phone", "0612345678"},
		{"login", "-phone", "31612345678@s.whatsapp.net"},
		{"login", "-phone", "+31612345678", "-png", "x.png"},
	} {
		link := &fakeLink{}
		if got := run(t, t.TempDir(), link, args...); got.code != exitUsage || len(link.calls) != 0 {
			t.Errorf("%q: %+v, calls %q", args, got, link.calls)
		}
	}
}
