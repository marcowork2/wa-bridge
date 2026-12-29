package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mau.fi/whatsmeow/types"
)

// Fetch asks the phone for up to count messages of a chat that are older
// than the last stored one, or than before when that is not zero. It returns how many messages the phone sent.
func (s *Session) Fetch(ctx context.Context, chat string, count int, before time.Time) (int, error) {
	jid, err := types.ParseJID(chat)
	if err != nil {
		return 0, fmt.Errorf("chat: %w", err)
	}
	last, err := s.archive.Latest(ctx, chat, 1)
	if err != nil {
		return 0, err
	}
	if len(last) == 0 {
		return 0, errors.New("the archive needs at least one message of this chat")
	}
	anchor := &types.MessageInfo{
		MessageSource: types.MessageSource{Chat: jid, IsFromMe: last[0].FromMe},
		ID:            last[0].ID, Timestamp: last[0].Time,
	}
	if !before.IsZero() {
		anchor.Timestamp = before
	}
	n := 0
	err = s.connected(ctx, func() error {
		if _, err := s.client.SendPeerMessage(ctx, s.client.BuildHistorySyncRequest(anchor, count)); err != nil {
			return fmt.Errorf("ask the phone: %w", err)
		}
		select {
		case n = <-s.history:
			return nil
		case err := <-s.ended:
			return err
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.AnswerTimeout):
			return ErrNoAnswer
		}
	})
	return n, err
}
