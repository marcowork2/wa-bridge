package session

import (
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow/types"
)

// Me stands for the chat with yourself.
const Me = "me"

// Recipient turns "me", a phone number such as +31612345678 or a JID into a
// JID. It does not accept names: a name can match the wrong person, and a sent
// message cannot be called back.
func (s *Session) Recipient(to string) (types.JID, error) {
	if to == Me {
		self, ok := s.device.Self()
		if !ok {
			return types.JID{}, ErrNotLinked
		}
		return self, nil
	}
	return ParseRecipient(to)
}

// ParseRecipient does the same as Recipient, except for "me".
func ParseRecipient(to string) (types.JID, error) {
	invalid := fmt.Errorf("%q is not a recipient; use me, a number such as +31612345678, or a JID from: wa chats", to)
	if number, ok := strings.CutPrefix(to, "+"); ok {
		const shortest, longest = 7, 15 // digits in an international number
		if !digits(number) || len(number) < shortest || len(number) > longest {
			return types.JID{}, invalid
		}
		return types.NewJID(number, types.DefaultUserServer), nil
	}
	user, server, ok := strings.Cut(to, "@")
	if !ok || !digits(strings.ReplaceAll(user, "-", "")) {
		return types.JID{}, invalid
	}
	switch server {
	case types.DefaultUserServer, types.HiddenUserServer, types.GroupServer:
		return types.NewJID(user, server), nil
	}
	return types.JID{}, invalid
}

func digits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}
