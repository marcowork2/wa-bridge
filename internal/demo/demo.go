// Package demo has invented chats, to try the program without an account.
package demo

import (
	"context"
	"fmt"
	"time"

	"github.com/marcowork2/wa-bridge/internal/archive"
)

const (
	me      = "31600000000@s.whatsapp.net"
	ada     = "31600000001@s.whatsapp.net"
	grace   = "31600000002@s.whatsapp.net"
	sailing = "31600000001-1700000000@g.us"
)

var names = map[string]string{ada: "Ada", grace: "Grace", sailing: "Sailing"}

// script has the messages in order. An empty sender is you.
var script = []struct{ at, chat, sender, text string }{
	{"2026-06-03 18:40", grace, grace, "Did the backup run?"},
	{"2026-06-03 18:42", grace, "", "Yes, all green"},
	{"2026-06-03 18:42", grace, grace, "[document] report.pdf"},
	{"2026-06-04 08:15", ada, ada, "Coffee on Thursday?"},
	{"2026-06-04 08:31", ada, "", "Ten o'clock at the harbour"},
	{"2026-06-05 09:10", sailing, grace, "Who is coming on Sunday?"},
	{"2026-06-05 09:12", sailing, ada, "Me! The wind is good on Sunday"},
	{"2026-06-05 09:13", sailing, ada, "[photo] the new sail"},
	{"2026-06-05 09:15", sailing, "", "Count me in"},
}

// Fill puts the invented chats in an empty archive.
func Fill(ctx context.Context, a *archive.Archive) error {
	chats, err := a.Chats(ctx, "")
	if err != nil {
		return err
	}
	if len(chats) > 0 {
		return fmt.Errorf("the archive already has %d chats; use an empty folder: WA_DIR=/tmp/wa-demo wa demo", len(chats))
	}
	for chat, name := range names {
		if err := a.SetName(ctx, chat, name); err != nil {
			return err
		}
	}
	for i, m := range script {
		at, err := time.ParseInLocation("2006-01-02 15:04", m.at, time.Local)
		if err != nil {
			return err
		}
		sender := m.sender
		if sender == "" {
			sender = me
		}
		if err := a.Save(ctx, archive.Message{
			ID: fmt.Sprintf("DEMO%02d", i), Chat: m.chat, Sender: sender, PushName: names[m.sender],
			Time: at, FromMe: m.sender == "", Text: m.text,
		}); err != nil {
			return err
		}
	}
	return nil
}
