package session

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/marcowork2/wa-bridge/internal/archive"
	"github.com/marcowork2/wa-bridge/internal/sqlitefile"
)

var (
	self = types.NewJID("31600000000", types.DefaultUserServer)
	ada  = types.NewJID("31600000001", types.DefaultUserServer)
	bob  = types.NewJID("31600000002", types.DefaultUserServer)
	when = time.Unix(1_750_000_000, 0)

	errBroken = errors.New("broken")
)

// fake plays WhatsApp. An event in arrives is delivered after connecting.
type fake struct {
	t       *testing.T
	handler whatsmeow.EventHandler
	arrives []any
	qr      []whatsmeow.QRChannelItem
	answer  any  // the reply of the phone to a request for history
	silent  bool // connects, but never logs in

	onConnect func()

	connectErr, sendErr, uploadErr, downloadErr, qrErr, pairErr error

	open      int
	sent      []*waE2E.Message
	paired    []string
	loggedOut bool
}

func (f *fake) AddEventHandler(h whatsmeow.EventHandler) uint32 { f.handler = h; return 1 }

func (f *fake) Connect() error {
	if f.connectErr != nil {
		return f.connectErr
	}
	f.open++
	if f.onConnect != nil {
		f.onConnect()
	}
	for _, e := range f.arrives {
		f.handler(e)
	}
	return nil
}

func (f *fake) WaitForConnection(time.Duration) bool { return !f.silent }
func (f *fake) Disconnect()                          { f.open-- }
func (f *fake) Logout(context.Context) error         { f.loggedOut = true; return nil }

func (f *fake) GetQRChannel(context.Context) (<-chan whatsmeow.QRChannelItem, error) {
	c := make(chan whatsmeow.QRChannelItem, len(f.qr))
	for _, item := range f.qr {
		c <- item
	}
	close(c)
	return c, f.qrErr
}

func (f *fake) PairPhone(_ context.Context, phone string, _ bool, _ whatsmeow.PairClientType, _ string) (string, error) {
	f.paired = append(f.paired, phone)
	return "ABCD-EFGH", f.pairErr
}

func (f *fake) ParseWebMessage(chat types.JID, m *waWeb.WebMessageInfo) (*events.Message, error) {
	if m.GetMessage() == nil {
		return nil, errBroken
	}
	e := message(m.GetKey().GetID(), chat, m.GetMessage())
	e.Info.Timestamp = when.Add(-time.Hour) // history is older than the anchor
	return e, nil
}

func (f *fake) SendMessage(_ context.Context, _ types.JID, m *waE2E.Message, _ ...whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
	if f.open != 1 {
		f.t.Error("sending without a connection")
	}
	f.sent = append(f.sent, m)
	return whatsmeow.SendResponse{ID: "SENT", Timestamp: when}, f.sendErr
}

func (f *fake) Upload(context.Context, []byte, whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
	return whatsmeow.UploadResponse{URL: "u"}, f.uploadErr
}

func (f *fake) Download(context.Context, whatsmeow.DownloadableMessage) ([]byte, error) {
	return []byte("data"), f.downloadErr
}

func (f *fake) SendPeerMessage(_ context.Context, m *waE2E.Message) (whatsmeow.SendResponse, error) {
	f.sent = append(f.sent, m)
	if f.answer != nil {
		f.handler(f.answer)
	}
	return whatsmeow.SendResponse{}, f.sendErr
}

func (f *fake) BuildHistorySyncRequest(info *types.MessageInfo, _ int) *waE2E.Message {
	return &waE2E.Message{Conversation: proto.String(info.ID + " " + info.Timestamp.UTC().Format(time.DateOnly))}
}

type fakeDevice struct{ linked bool }

func (d fakeDevice) Self() (types.JID, bool) { return self, d.linked }

func (d fakeDevice) ContactName(_ context.Context, jid types.JID) string {
	if jid == ada {
		return "Ada Lovelace"
	}
	return ""
}

func message(id string, from types.JID, m *waE2E.Message) *events.Message {
	return &events.Message{Message: m, Info: types.MessageInfo{
		MessageSource: types.MessageSource{Chat: from, Sender: from}, ID: id, PushName: "Someone", Timestamp: when,
	}}
}

func text(s string) *waE2E.Message { return &waE2E.Message{Conversation: &s} }

func change(kind waE2E.ProtocolMessage_Type, id string, edited *waE2E.Message) *waE2E.Message {
	return &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
		Type: &kind, Key: &waCommon.MessageKey{ID: &id}, EditedMessage: edited,
	}}
}

func setup(t *testing.T, f *fake, linked bool) (*Session, *archive.Archive, *bytes.Buffer) {
	t.Helper()
	a, err := archive.Open(t.Context(), filepath.Join(t.TempDir(), "messages.db"))
	if err != nil {
		t.Fatal(err)
	}
	f.t = t
	var log bytes.Buffer
	s := New(f, fakeDevice{linked}, a, &log)
	s.Grace, s.AnswerTimeout, s.ConnectTimeout = 0, 20*time.Millisecond, 0
	t.Cleanup(func() {
		_ = a.Close()
		if f.open != 0 {
			t.Errorf("%d connections left open", f.open)
		}
	})
	return s, a, &log
}

func texts(t *testing.T, a *archive.Archive, chat types.JID) []string {
	t.Helper()
	ms, err := a.Latest(t.Context(), chat.String(), 50)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, m := range ms {
		out = append(out, m.Text)
	}
	return out
}

func TestSyncStoresWhatArrives(t *testing.T) {
	f := &fake{arrives: []any{
		message("1", ada, text("first")),
		message("2", ada, text("tpyo")),
		message("3", ada, text("secret")),
		message("4", ada, &waE2E.Message{}),
		message("5", ada, &waE2E.Message{ImageMessage: &waE2E.ImageMessage{}}),
		message("6", ada, change(waE2E.ProtocolMessage_MESSAGE_EDIT, "2", text("typo"))),
		message("7", ada, change(waE2E.ProtocolMessage_REVOKE, "3", nil)),
		message("8", bob, change(waE2E.ProtocolMessage_REVOKE, "1", nil)),
		message("9", ada, change(waE2E.ProtocolMessage_EPHEMERAL_SETTING, "1", nil)),
		&events.OfflineSyncCompleted{Count: 9},
		&events.UndecryptableMessage{Info: types.MessageInfo{ID: "lost"}},
	}}
	s, a, log := setup(t, f, true)
	if err := s.Sync(t.Context(), time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if got := texts(t, a, ada); !slices.Equal(got, []string{"first", "typo", archive.Deleted, "[photo]"}) {
		t.Errorf("texts = %q", got)
	}
	if m, _ := a.Latest(t.Context(), ada.String(), 1); m[0].Raw == nil {
		t.Error("the media data is missing")
	}
	if c, err := a.FindChat(t.Context(), "Ada Lovelace"); err != nil || c.JID != ada.String() {
		t.Errorf("the address book name is missing: %v", err)
	}
	if out := log.String(); !strings.Contains(out, "9 missed") || !strings.Contains(out, `"lost"`) {
		t.Errorf("log = %s", out)
	}
}

func TestSyncEnds(t *testing.T) {
	stopped, stop := context.WithCancel(t.Context())
	defer stop()
	s, _, _ := setup(t, &fake{onConnect: stop}, true)
	if err := s.Sync(stopped, 0); err != nil {
		t.Errorf("stopped by the user: %v", err)
	}
	for want, event := range map[error]any{ErrLoggedOut: &events.LoggedOut{}, ErrReplaced: &events.StreamReplaced{}} {
		s, _, _ := setup(t, &fake{arrives: []any{event, &events.StreamReplaced{}}}, true)
		if err := s.Sync(t.Context(), 0); !errors.Is(err, want) {
			t.Errorf("got %v, want %v", err, want)
		}
	}
}

func TestConnectFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		f      *fake
		linked bool
		want   string
	}{
		"not linked":  {&fake{}, false, ErrNotLinked.Error()},
		"no network":  {&fake{connectErr: errBroken}, true, "broken"},
		"no answer":   {&fake{silent: true}, true, "in time"},
		"removed":     {&fake{silent: true, arrives: []any{&events.LoggedOut{}}}, true, ErrLoggedOut.Error()},
		"send failed": {&fake{sendErr: errBroken}, true, "send: broken"},
	} {
		s, a, _ := setup(t, tc.f, tc.linked)
		if _, err := s.SendText(t.Context(), ada, "hi"); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
		if got := texts(t, a, ada); len(got) != 0 {
			t.Errorf("%s: stored %q", name, got)
		}
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	s, _, _ := setup(t, &fake{}, true)
	if err := s.Logout(gone); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func TestSendIsStored(t *testing.T) {
	f := &fake{}
	s, a, _ := setup(t, f, true)
	if id, err := s.SendText(t.Context(), ada, "hello"); err != nil || id != "SENT" {
		t.Errorf("got %q, %v", id, err)
	}
	if got := texts(t, a, ada); !slices.Equal(got, []string{"hello"}) {
		t.Errorf("stored %q", got)
	}
	if len(f.sent) != 1 {
		t.Errorf("sent %d messages", len(f.sent))
	}
}

func TestSendRefusesNothing(t *testing.T) {
	f := &fake{}
	s, _, _ := setup(t, f, true)
	if _, err := s.SendText(t.Context(), ada, ""); err == nil || len(f.sent) != 0 {
		t.Errorf("got %v, sent %d", err, len(f.sent))
	}
}

func TestSentButNotStoredIsNoFailure(t *testing.T) {
	s, a, log := setup(t, &fake{}, true)
	_ = a.Close()
	if id, err := s.SendText(t.Context(), ada, "hello"); err != nil || id != "SENT" {
		t.Errorf("got %q, %v", id, err)
	}
	if !strings.Contains(log.String(), "sent, but not stored") {
		t.Errorf("log = %s", log)
	}
}

func history(messages ...*waWeb.WebMessageInfo) *events.HistorySync {
	c := &waHistorySync.Conversation{ID: proto.String(ada.String()), Name: proto.String("Ada")}
	for _, m := range messages {
		c.Messages = append(c.Messages, &waHistorySync.HistorySyncMsg{Message: m})
	}
	return &events.HistorySync{Data: &waHistorySync.HistorySync{Conversations: []*waHistorySync.Conversation{
		{ID: proto.String("a.b.c@d")}, c,
	}}}
}

func webMessage(id, s string) *waWeb.WebMessageInfo {
	return &waWeb.WebMessageInfo{Key: &waCommon.MessageKey{ID: &id}, Message: text(s)}
}

func TestSyncStoresHistory(t *testing.T) {
	s, a, log := setup(t, &fake{arrives: []any{history(webMessage("0", "older"), &waWeb.WebMessageInfo{})}}, true)
	if err := s.Sync(t.Context(), time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if got := texts(t, a, ada); !slices.Equal(got, []string{"older"}) {
		t.Errorf("stored %q", got)
	}
	if out := log.String(); !strings.Contains(out, "history: 1 messages") || !strings.Contains(out, "unknown chat") {
		t.Errorf("log = %s", out)
	}
}

func TestLogin(t *testing.T) {
	code := whatsmeow.QRChannelItem{Event: "code", Code: "qr"}
	for name, tc := range map[string]struct {
		f       *fake
		linked  bool
		showErr error
		want    string
	}{
		"success":    {f: &fake{qr: []whatsmeow.QRChannelItem{code, whatsmeow.QRChannelSuccess}}},
		"linked":     {f: &fake{}, linked: true, want: ErrAlreadyLinked.Error()},
		"timeout":    {f: &fake{qr: []whatsmeow.QRChannelItem{code, whatsmeow.QRChannelTimeout}}, want: "timeout"},
		"refused":    {f: &fake{qr: []whatsmeow.QRChannelItem{{Event: "error", Error: errBroken}}}, want: "broken"},
		"closed":     {f: &fake{}, want: "not used in time"},
		"no channel": {f: &fake{qrErr: errBroken}, want: "broken"},
		"no network": {f: &fake{connectErr: errBroken}, want: "broken"},
		"no screen":  {f: &fake{qr: []whatsmeow.QRChannelItem{code}}, showErr: errBroken, want: "broken"},
	} {
		s, _, _ := setup(t, tc.f, tc.linked)
		shown := ""
		err := s.Login(t.Context(), time.Millisecond, func(c string) error { shown = c; return tc.showErr })
		if tc.want == "" && (err != nil || shown != "qr") || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: shown %q, %v", name, shown, err)
		}
	}
}

func TestLoginWithCode(t *testing.T) {
	code := whatsmeow.QRChannelItem{Event: "code", Code: "qr"}
	for name, tc := range map[string]struct {
		f    *fake
		want string
	}{
		// The second QR code must not replace the code on the screen.
		"success": {f: &fake{qr: []whatsmeow.QRChannelItem{code, code, whatsmeow.QRChannelSuccess}}},
		"refused": {f: &fake{qr: []whatsmeow.QRChannelItem{code}, pairErr: errBroken}, want: "ask for a code: broken"},
		"timeout": {f: &fake{qr: []whatsmeow.QRChannelItem{code, whatsmeow.QRChannelTimeout}}, want: "timeout"},
	} {
		s, _, _ := setup(t, tc.f, false)
		var shown []string
		err := s.LoginWithCode(t.Context(), time.Millisecond, ada, func(c string) error { shown = append(shown, c); return nil })
		if tc.want == "" && (err != nil || !slices.Equal(shown, []string{"ABCD-EFGH"})) ||
			tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: shown %q, %v", name, shown, err)
		}
		if !slices.Equal(tc.f.paired, []string{ada.User}) {
			t.Errorf("%s: asked for %q", name, tc.f.paired)
		}
	}
}

func TestLogout(t *testing.T) {
	f := &fake{}
	s, _, _ := setup(t, f, true)
	if err := s.Logout(t.Context()); err != nil || !f.loggedOut {
		t.Errorf("logged out = %v, %v", f.loggedOut, err)
	}
}

func TestRecipient(t *testing.T) {
	s, _, _ := setup(t, &fake{}, true)
	for in, want := range map[string]string{
		"me":                         self.String(),
		"+31600000001":               ada.String(),
		"31600000001@s.whatsapp.net": ada.String(),
		"123-456@g.us":               "123-456@g.us",
		"123456789@lid":              "123456789@lid",
	} {
		if got, err := s.Recipient(in); err != nil || got.String() != want {
			t.Errorf("Recipient(%q) = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "Ada", "0612345678", "+", "+31x", "+123456", "@g.us", "1@example.com", "status@broadcast"} {
		if got, err := s.Recipient(in); err == nil {
			t.Errorf("Recipient(%q) = %v, want an error", in, got)
		}
	}
	s, _, _ = setup(t, &fake{}, false)
	if _, err := s.Recipient("me"); !errors.Is(err, ErrNotLinked) {
		t.Errorf("not linked: %v", err)
	}
}

func TestOpenMakesAnUnlinkedDevice(t *testing.T) {
	dir := t.TempDir()
	a, err := archive.Open(t.Context(), filepath.Join(dir, "messages.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	var log bytes.Buffer
	for range 2 { // new, and again with the existing file
		s, closeLink, err := Open(t.Context(), dir, a, &log, "ERROR")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Sync(t.Context(), time.Second); !errors.Is(err, ErrNotLinked) {
			t.Errorf("sync: %v", err)
		}
		if name := s.device.ContactName(t.Context(), ada); name != "" {
			t.Errorf("name = %q", name)
		}
		if err := closeLink(); err != nil {
			t.Error(err)
		}
	}
	if _, _, err := Open(t.Context(), filepath.Join(dir, "missing"), a, &log, ""); err == nil {
		t.Error("want an error for a missing folder")
	}
}

func TestContactNamePrefersTheAddressBook(t *testing.T) {
	db, err := sqlitefile.Open(filepath.Join(t.TempDir(), LinkFile))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var log bytes.Buffer
	dev, err := loadDevice(t.Context(), db, newLogger(&log, "ERROR"))
	if err != nil {
		t.Fatal(err)
	}
	d := device{dev}
	if got := d.ContactName(t.Context(), ada); got != "" {
		t.Errorf("without contacts: %q", got)
	}
	contacts := contactStore{ada: {Found: true, PushName: "ada95", FullName: "Ada Lovelace"}, bob: {Found: true, PushName: "bob"}, self: {Found: true}}
	dev.Contacts = contacts
	for jid, want := range map[types.JID]string{ada: "Ada Lovelace", bob: "bob", self: "", types.NewJID("9", "lid"): ""} {
		if got := d.ContactName(t.Context(), jid); got != want {
			t.Errorf("name of %s = %q, want %q", jid, got, want)
		}
	}
	id := types.JID{User: "31600000000", Device: 7, Server: types.DefaultUserServer}
	dev.ID = &id
	if jid, ok := d.Self(); !ok || jid != self {
		t.Errorf("self = %v, %v", jid, ok)
	}
}

type contactStore map[types.JID]types.ContactInfo

func (c contactStore) GetContact(_ context.Context, jid types.JID) (types.ContactInfo, error) {
	return c[jid], nil
}
func (contactStore) PutPushName(context.Context, types.JID, string) (bool, string, error) {
	return false, "", nil
}
func (contactStore) PutBusinessName(context.Context, types.JID, string) (bool, string, error) {
	return false, "", nil
}
func (contactStore) PutContactName(context.Context, types.JID, string, string) error { return nil }
func (contactStore) PutAllContactNames(context.Context, []store.ContactEntry) error  { return nil }
func (contactStore) PutManyRedactedPhones(context.Context, []store.RedactedPhoneEntry) error {
	return nil
}
func (contactStore) GetAllContacts(context.Context) (map[types.JID]types.ContactInfo, error) {
	return nil, nil
}

func TestLoggerFiltersAndCleans(t *testing.T) {
	var out bytes.Buffer
	l := newLogger(&out, "warn").Sub("db")
	l.Debugf("a")
	l.Infof("b")
	l.Warnf("c\n%s", "\x1b[2J")
	l.Errorf("d")
	if got, want := out.String(), "WARN whatsapp/db: c [2J\nERROR whatsapp/db: d\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if newLogger(&out, "nonsense").level != levels["ERROR"] {
		t.Error("an unknown level must be quiet")
	}
}

func TestOpenRefusesASecondProgram(t *testing.T) {
	dir := t.TempDir()
	_, closeFirst, err := Open(t.Context(), dir, nil, io.Discard, "ERROR")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Open(t.Context(), dir, nil, io.Discard, "ERROR"); !errors.Is(err, ErrInUse) {
		t.Errorf("second program: %v", err)
	}
	if err := closeFirst(); err != nil {
		t.Fatal(err)
	}
	// A failure after taking the lock must release it as well.
	if err := os.Rename(filepath.Join(dir, LinkFile), filepath.Join(dir, "old")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, LinkFile), 0o700); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, _, err := Open(t.Context(), dir, nil, io.Discard, "ERROR"); err == nil || errors.Is(err, ErrInUse) {
			t.Errorf("a folder in place of the link: %v", err)
		}
	}
}
