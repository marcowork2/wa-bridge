package archive

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/marcowork2/wa-bridge/internal/sqlitefile"
)

const (
	ada   = "31600000001@s.whatsapp.net"
	adam  = "31600000002@s.whatsapp.net"
	group = "123-456@g.us"
)

func open(t *testing.T) *Archive {
	t.Helper()
	a, err := Open(t.Context(), filepath.Join(t.TempDir(), "messages.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a
}

func save(t *testing.T, a *Archive, ms ...Message) {
	t.Helper()
	for _, m := range ms {
		if err := a.Save(t.Context(), m); err != nil {
			t.Fatal(err)
		}
	}
}

func at(minute int) time.Time { return time.Unix(1_750_000_000+int64(minute)*60, 0) }

func filled(t *testing.T) *Archive {
	t.Helper()
	a := open(t)
	save(t, a,
		Message{ID: "1", Chat: ada, Sender: ada, PushName: "Ada", Time: at(1), Text: "100% sure"},
		Message{ID: "2", Chat: ada, Sender: "me", Time: at(2), FromMe: true, Text: "Good Morning"},
		Message{ID: "3", Chat: adam, Sender: adam, PushName: "Adam", Time: at(3), Text: "[photo] boat", Raw: []byte{1}},
		Message{ID: "4", Chat: group, Sender: ada, PushName: "Ada", Time: at(4), Text: "good evening"},
	)
	if err := a.SetName(t.Context(), group, "Sailing"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetName(t.Context(), ada, ""); err != nil {
		t.Fatal(err)
	}
	return a
}

func ids(ms []Message) []string {
	out := []string{}
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return out
}

func TestChatsAreNamedAndLatestFirst(t *testing.T) {
	got, err := filled(t).Chats(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, c := range got {
		names = append(names, c.Name)
	}
	if !slices.Equal(names, []string{"Sailing", "Adam", "Ada"}) {
		t.Errorf("names = %v", names)
	}
	if got[2].Count != 2 || !got[2].Last.Equal(at(2)) {
		t.Errorf("Ada = %+v", got[2])
	}
}

func TestFindChatNeverGuesses(t *testing.T) {
	a := filled(t)
	for query, want := range map[string]string{"SAIL": group, "ada": ada, adam: adam, "00002@": adam} {
		if c, err := a.FindChat(t.Context(), query); err != nil || c.JID != want {
			t.Errorf("FindChat(%q) = %q, %v, want %q", query, c.JID, err, want)
		}
	}
	var many *AmbiguousError
	if _, err := a.FindChat(t.Context(), "ad"); !errors.As(err, &many) || len(many.Chats) != 2 || many.Error() == "" {
		t.Errorf("ad: %v", err)
	}
	for _, query := range []string{"", " ", "nobody"} {
		if _, err := a.FindChat(t.Context(), query); !errors.Is(err, ErrNoChat) {
			t.Errorf("FindChat(%q): %v", query, err)
		}
	}
}

func TestLatest(t *testing.T) {
	a, ctx := filled(t), t.Context()
	for name, tc := range map[string]struct {
		get  func() ([]Message, error)
		want []string
	}{
		"latest":        {func() ([]Message, error) { return a.Latest(ctx, ada, 10) }, []string{"1", "2"}},
		"latest limit":  {func() ([]Message, error) { return a.Latest(ctx, ada, 1) }, []string{"2"}},
		"search case":   {func() ([]Message, error) { return a.Search(ctx, "GOOD", "", 10) }, []string{"2", "4"}},
		"search chat":   {func() ([]Message, error) { return a.Search(ctx, "good", group, 10) }, []string{"4"}},
		"search limit":  {func() ([]Message, error) { return a.Search(ctx, "good", "", 1) }, []string{"4"}},
		"percent":       {func() ([]Message, error) { return a.Search(ctx, "%", "", 10) }, []string{"1"}},
		"underscore":    {func() ([]Message, error) { return a.Search(ctx, "_", "", 10) }, []string{}},
		"with media":    {func() ([]Message, error) { return a.WithMedia(ctx, adam, 10) }, []string{"3"}},
		"without media": {func() ([]Message, error) { return a.WithMedia(ctx, ada, 10) }, []string{}},
	} {
		got, err := tc.get()
		if err != nil || !slices.Equal(ids(got), tc.want) {
			t.Errorf("%s = %v, %v, want %v", name, ids(got), err, tc.want)
		}
	}
}

func TestSaveAgainAddsOnlyMediaData(t *testing.T) {
	a, ctx := filled(t), t.Context()
	save(t, a, Message{ID: "1", Chat: ada, Text: "changed", Time: at(9), Raw: []byte{7}})
	got, err := a.Latest(ctx, ada, 2)
	if err != nil || got[0].Text != "100% sure" || len(got[0].Raw) != 1 {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestOnlyTheSenderCanEditOrDelete(t *testing.T) {
	a, ctx := filled(t), t.Context()
	text := func() string {
		m, err := a.Latest(ctx, adam, 1)
		if err != nil {
			t.Fatal(err)
		}
		return m[0].Text
	}
	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	do(a.Edit(ctx, adam, "3", ada, "forged"))
	do(a.Delete(ctx, adam, "3", ada))
	if got := text(); got != "[photo] boat" {
		t.Errorf("another sender changed the text to %q", got)
	}
	do(a.Edit(ctx, adam, "3", adam, "[photo] ship"))
	if got := text(); got != "[photo] ship" {
		t.Errorf("after edit: %q", got)
	}
	do(a.Delete(ctx, adam, "3", adam))
	do(a.Edit(ctx, adam, "3", adam, "back"))
	save(t, a, Message{ID: "3", Chat: adam, Text: "[photo] boat", Raw: []byte{1}})
	if got := text(); got != Deleted {
		t.Errorf("a deleted message came back as %q", got)
	}
	if m, _ := a.Latest(ctx, adam, 1); m[0].Raw != nil {
		t.Error("the media data of a deleted message came back")
	}
}

func TestOpenKeepsAnOldArchive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages.db")
	db, err := sqlitefile.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`create table messages(id text, chat text, sender text, push_name text,
		ts integer, from_me integer, text text, raw blob, primary key(chat,id));
		insert into messages values('1','c','s','Ada',1,0,'old',null)`)
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	for range 2 {
		a, err := Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if m, err := a.Latest(t.Context(), "c", 1); err != nil || len(m) != 1 || m[0].Text != "old" {
			t.Errorf("got %+v, %v", m, err)
		}
		_ = a.Close()
	}
}

func TestOpenRefusesANewerLayout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages.db")
	db, err := sqlitefile.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`pragma user_version = 99`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if _, err := Open(t.Context(), path); err == nil {
		t.Error("want an error")
	}
	if _, err := Open(t.Context(), t.TempDir()); err == nil {
		t.Error("a folder is not a database")
	}
}

func TestErrorsAreReported(t *testing.T) {
	a := filled(t)
	_ = a.Close()
	ctx := context.Background()
	_, chats := a.Chats(ctx, "")
	_, find := a.FindChat(ctx, "x")
	_, latest := a.Latest(ctx, "x", 1)
	for name, err := range map[string]error{
		"chats": chats, "find": find, "latest": latest,
		"save": a.Save(ctx, Message{}), "edit": a.Edit(ctx, "", "", "", ""),
		"delete": a.Delete(ctx, "", "", ""), "name": a.SetName(ctx, "c", "n"),
	} {
		if err == nil {
			t.Errorf("%s: want an error from a closed archive", name)
		}
	}
}
