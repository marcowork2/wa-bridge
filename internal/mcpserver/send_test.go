package mcpserver

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func TestSendOnlyToAllowedRecipients(t *testing.T) {
	var sent []string
	var fail error
	allowed := types.NewJID("1", types.HiddenUserServer)
	cs := connect(t, New("test", filled(t), &Sending{
		Allowed: []types.JID{allowed},
		Send: func(_ context.Context, to types.JID, text string) (string, error) {
			sent = append(sent, to.String()+" "+text)
			return "ID", fail
		},
	}))
	if help := cs.InitializeResult().Instructions; !strings.Contains(help, "only to: 1@lid") {
		t.Errorf("the instructions do not name the recipients: %s", help)
	}
	for name, tt := range map[string]struct{ to, text, want string }{
		"another chat": {"2@lid", "hi", "allowed only: 1@lid"},
		"a name":       {"Ada", "hi", "not allowed"},
		"nobody":       {"", "hi", "not allowed"},
		"no text":      {"1@lid", " \n", "text is empty"},
	} {
		if got, isError := call(t, cs, "whatsapp_send", map[string]any{"to": tt.to, "text": tt.text}); !isError || !strings.Contains(got, tt.want) {
			t.Errorf("%s: error %v, %s", name, isError, got)
		}
	}
	if len(sent) != 0 {
		t.Fatalf("sent %q", sent)
	}
	if got, isError := call(t, cs, "whatsapp_send", map[string]any{"to": "1@lid", "text": "hi"}); isError || got != "sent to 1@lid, id ID" {
		t.Errorf("error %v, %s", isError, got)
	}
	if !slices.Equal(sent, []string{"1@lid hi"}) {
		t.Errorf("sent %q", sent)
	}
	fail = errors.New("no network")
	if got, isError := call(t, cs, "whatsapp_send", map[string]any{"to": "1@lid", "text": "hi"}); !isError || !strings.Contains(got, "no network") {
		t.Errorf("error %v, %s", isError, got)
	}
}
