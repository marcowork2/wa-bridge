package session

import (
	"context"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/marcowork2/wa-bridge/internal/archive"
	"github.com/marcowork2/wa-bridge/internal/content"
)

// handle stores what arrives. The library calls it for one event at a time,
// and it uses its own context: a message that was delivered must be stored,
// because WhatsApp does not deliver it again.
func (s *Session) handle(event any) {
	ctx := context.Background()
	switch e := event.(type) {
	case *events.Message:
		s.store(ctx, e)
	case *events.HistorySync:
		s.storeHistory(ctx, e)
	case *events.OfflineSyncCompleted:
		s.logf("received %d missed events", e.Count)
	case *events.UndecryptableMessage:
		s.logf("warning: message %q from %s could not be decrypted", e.Info.ID, e.Info.Timestamp.Format("2006-01-02 15:04"))
	case *events.LoggedOut:
		s.end(ErrLoggedOut)
	case *events.StreamReplaced:
		s.end(ErrReplaced)
	}
}

func (s *Session) end(err error) {
	select {
	case s.ended <- err:
	default: // the first reason is the real one
	}
}

func (s *Session) store(ctx context.Context, e *events.Message) {
	chat, sender := e.Info.Chat.ToNonAD().String(), e.Info.Sender.ToNonAD().String()
	var err error
	if change := e.Message.GetProtocolMessage(); change != nil {
		id := change.GetKey().GetID()
		switch change.GetType() {
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			if text := content.Text(change.GetEditedMessage()); text != "" {
				err = s.archive.Edit(ctx, chat, id, sender, text)
			}
		case waE2E.ProtocolMessage_REVOKE:
			err = s.archive.Delete(ctx, chat, id, sender)
		default: // settings and keys, not for people
		}
	} else if text := content.Text(e.Message); text != "" {
		m := archive.Message{
			ID: e.Info.ID, Chat: chat, Sender: sender, PushName: e.Info.PushName,
			Time: e.Info.Timestamp, FromMe: e.Info.IsFromMe, Text: text,
		}
		if media, _ := content.Media(e.Message); media != nil {
			m.Raw, err = proto.Marshal(e.Message)
		}
		if err == nil {
			err = s.archive.Save(ctx, m)
		}
	}
	if err != nil {
		s.logf("warning: message %q was not stored: %v", e.Info.ID, err)
	}
}

func (s *Session) storeHistory(ctx context.Context, e *events.HistorySync) {
	n := 0
	for _, conv := range e.Data.GetConversations() {
		jid, err := types.ParseJID(conv.GetID())
		if err != nil {
			s.logf("warning: history of an unknown chat was skipped: %v", err)
			continue
		}
		if err := s.archive.SetName(ctx, jid.ToNonAD().String(), conv.GetName()); err != nil {
			s.logf("warning: %v", err)
		}
		for _, h := range conv.GetMessages() {
			m, err := s.client.ParseWebMessage(jid, h.GetMessage())
			if err != nil {
				continue // for example a notice that somebody joined a group
			}
			s.store(ctx, m)
			n++
		}
	}
	s.logf("received history: %d messages", n)
	if n == 0 {
		return // names and settings arrive in deliveries of their own
	}
	select {
	case s.history <- n:
	default: // nobody asked for it
	}
}
