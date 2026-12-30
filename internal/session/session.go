// Package session talks to WhatsApp as a linked device and keeps the archive
// up to date.
package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/marcowork2/wa-bridge/internal/archive"
	"github.com/marcowork2/wa-bridge/internal/content"
)

// Client is the part of whatsmeow that a session needs.
type Client interface {
	AddEventHandler(whatsmeow.EventHandler) uint32
	Connect() error
	WaitForConnection(time.Duration) bool
	Disconnect()
	Logout(context.Context) error
	GetQRChannel(context.Context) (<-chan whatsmeow.QRChannelItem, error)
	PairPhone(ctx context.Context, phone string, notify bool, kind whatsmeow.PairClientType, name string) (string, error)
	ParseWebMessage(types.JID, *waWeb.WebMessageInfo) (*events.Message, error)
	SendMessage(context.Context, types.JID, *waE2E.Message, ...whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error)
	Download(context.Context, whatsmeow.DownloadableMessage) ([]byte, error)
	SendPeerMessage(context.Context, *waE2E.Message) (whatsmeow.SendResponse, error)
	BuildHistorySyncRequest(*types.MessageInfo, int) *waE2E.Message
	Upload(context.Context, []byte, whatsmeow.MediaType) (whatsmeow.UploadResponse, error)
}

// Device knows the linked account and its address book.
type Device interface {
	// Self returns the JID of the account, or false when no phone is linked.
	Self() (types.JID, bool)
	// ContactName returns the name of a contact, or "".
	ContactName(context.Context, types.JID) string
}

// Errors that a user can act on.
var (
	ErrNotLinked     = errors.New("no phone is linked yet; run: wa login")
	ErrAlreadyLinked = errors.New("a phone is already linked; run: wa logout")
	ErrLoggedOut     = errors.New("the phone removed this link; run: wa login")
	ErrNoAnswer      = errors.New("the phone did not answer; open WhatsApp on it and try again")
	ErrInUse         = errors.New("another wa is using the link; wait until it is ready, or stop it")
	ErrReplaced      = errors.New("another program took over this link; use it on one machine at a time")
)

// Session is one use of the link with a phone.
type Session struct {
	client  Client
	device  Device
	archive *archive.Archive
	log     io.Writer

	ended   chan error // why the server ended the connection
	history chan int   // messages per history delivery

	// ConnectTimeout limits the wait for a working connection.
	ConnectTimeout time.Duration
	// Grace is the time that a connection stays open after sending. A phone
	// that cannot decrypt a message asks for it again, and only the running
	// program can answer that.
	Grace time.Duration
	// AnswerTimeout limits the wait for the phone when it is asked for history.
	AnswerTimeout time.Duration
}

// New returns a session that writes its progress to log.
func New(c Client, d Device, a *archive.Archive, log io.Writer) *Session {
	s := &Session{
		client: c, device: d, archive: a, log: log,
		ended: make(chan error, 1), history: make(chan int, 64),
		ConnectTimeout: 20 * time.Second, Grace: 2 * time.Second, AnswerTimeout: 40 * time.Second,
	}
	c.AddEventHandler(s.handle)
	return s
}

func (s *Session) logf(format string, args ...any) {
	_, _ = fmt.Fprintf(s.log, format+"\n", args...)
}

// Login links a phone. It calls show for every new QR code, and then receives
// history for the given time.
func (s *Session) Login(ctx context.Context, history time.Duration, show func(code string) error) error {
	return s.login(ctx, history, show)
}

// LoginWithCode does the same with one code that the owner of the phone number
// types on the phone.
func (s *Session) LoginWithCode(ctx context.Context, history time.Duration, phone types.JID, show func(code string) error) error {
	asked := false
	return s.login(ctx, history, func(string) error {
		if asked { // the server keeps sending QR codes; the first code stays valid
			return nil
		}
		asked = true
		// WhatsApp only accepts the name of a common browser and system here.
		code, err := s.client.PairPhone(ctx, phone.User, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
		if err != nil {
			return fmt.Errorf("ask for a code: %w", err)
		}
		return show(code)
	})
}

// login connects, calls onQR for every QR code and waits for the phone.
func (s *Session) login(ctx context.Context, history time.Duration, onQR func(code string) error) error {
	if _, ok := s.device.Self(); ok {
		return ErrAlreadyLinked
	}
	codes, err := s.client.GetQRChannel(ctx)
	if err != nil {
		return fmt.Errorf("ask for a QR code: %w", err)
	}
	if err := s.client.Connect(); err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer s.client.Disconnect()
	for item := range codes {
		switch item.Event {
		case whatsmeow.QRChannelEventCode:
			if err := onQR(item.Code); err != nil {
				return fmt.Errorf("show the code: %w", err)
			}
		case whatsmeow.QRChannelSuccess.Event:
			s.logf("linked; receiving history for %s", history)
			return s.receive(ctx, history)
		case whatsmeow.QRChannelEventError:
			return fmt.Errorf("link the phone: %w", item.Error)
		default:
			return fmt.Errorf("link the phone: %s", item.Event)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.New("link the phone: the code was not used in time")
}

// Sync receives messages for the given time, or until ctx ends when it is 0.
func (s *Session) Sync(ctx context.Context, d time.Duration) error {
	return s.connected(ctx, func() error { return s.receive(ctx, d) })
}

// receive waits while the event handler stores what arrives.
func (s *Session) receive(ctx context.Context, d time.Duration) error {
	var timeout <-chan time.Time
	if d > 0 {
		timer := time.NewTimer(d)
		defer timer.Stop()
		timeout = timer.C
	}
	var err error
	select {
	case <-ctx.Done(): // the user stopped it; that is not a failure
	case <-timeout:
	case err = <-s.ended:
	}
	return errors.Join(err, s.updateNames(context.WithoutCancel(ctx)))
}

// updateNames copies names from the address book to the archive, so that
// reading needs no access to the link.
func (s *Session) updateNames(ctx context.Context) error {
	chats, err := s.archive.Chats(ctx, "")
	if err != nil {
		return err
	}
	for _, c := range chats {
		jid, err := types.ParseJID(c.JID)
		if err != nil {
			continue
		}
		if err := s.archive.SetName(ctx, c.JID, s.device.ContactName(ctx, jid)); err != nil {
			return err
		}
	}
	return nil
}

// connected runs fn with a working connection.
func (s *Session) connected(ctx context.Context, fn func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, ok := s.device.Self(); !ok {
		return ErrNotLinked
	}
	if err := s.client.Connect(); err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer s.client.Disconnect()
	if !s.client.WaitForConnection(s.ConnectTimeout) {
		select {
		case err := <-s.ended:
			return err
		default:
			return errors.New("connect: WhatsApp did not answer in time")
		}
	}
	return fn()
}

// SendText sends a text message and returns its ID.
func (s *Session) SendText(ctx context.Context, to types.JID, text string) (string, error) {
	if text == "" {
		return "", errors.New("the message is empty")
	}
	var id string
	err := s.connected(ctx, func() (err error) {
		id, err = s.send(ctx, to, &waE2E.Message{Conversation: proto.String(text)})
		return err
	})
	return id, err
}

func (s *Session) send(ctx context.Context, to types.JID, m *waE2E.Message) (string, error) {
	resp, err := s.client.SendMessage(ctx, to, m)
	if err != nil {
		return "", fmt.Errorf("send: %w", err)
	}
	self, _ := s.device.Self()
	err = s.archive.Save(context.WithoutCancel(ctx), archive.Message{
		ID: resp.ID, Chat: to.ToNonAD().String(), Sender: self.ToNonAD().String(),
		Time: resp.Timestamp, FromMe: true, Text: content.Text(m),
	})
	if err != nil {
		// The message is out. An error here would invite sending it twice.
		s.logf("warning: sent, but not stored: %v", err)
	}
	select {
	case <-time.After(s.Grace):
	case <-ctx.Done():
	}
	return resp.ID, nil
}

// Logout removes the link from the phone. The archive stays.
func (s *Session) Logout(ctx context.Context) error {
	return s.connected(ctx, func() error { return s.client.Logout(ctx) })
}
