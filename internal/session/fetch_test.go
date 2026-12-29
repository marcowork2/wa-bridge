package session

import (
	"errors"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types/events"
)

func TestFetch(t *testing.T) {
	f := &fake{answer: history(webMessage("0", "older"), &waWeb.WebMessageInfo{})}
	s, a, _ := setup(t, f, true)
	if _, err := s.Fetch(t.Context(), ada.String(), 5, time.Time{}); err == nil {
		t.Error("an empty chat has no message to start from")
	}
	if _, err := s.Fetch(t.Context(), "a.b.c@d", 5, time.Time{}); err == nil {
		t.Error("want an error for a bad JID")
	}
	s.handle(message("1", ada, text("newest")))
	if n, err := s.Fetch(t.Context(), ada.String(), 5, time.Time{}); err != nil || n != 1 {
		t.Errorf("got %d, %v", n, err)
	}
	if got := texts(t, a, ada); len(got) != 2 {
		t.Errorf("stored %q", got)
	}
	if got := f.sent[0].GetConversation(); got != "1 2025-06-15" {
		t.Errorf("asked from %q", got)
	}
	if _, err := s.Fetch(t.Context(), ada.String(), 5, when.AddDate(1, 0, 0)); err != nil || f.sent[1].GetConversation() != "1 2026-06-15" {
		t.Errorf("asked from %q, %v", f.sent[1].GetConversation(), err)
	}
}

func TestFetchFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		f    *fake
		want error
	}{
		"no answer":  {&fake{}, ErrNoAnswer},
		"empty":      {&fake{answer: history()}, ErrNoAnswer},
		"logged out": {&fake{answer: &events.LoggedOut{}}, ErrLoggedOut},
		"not sent":   {&fake{sendErr: errBroken}, errBroken},
	} {
		s, _, _ := setup(t, tc.f, true)
		s.handle(message("1", ada, text("newest")))
		if _, err := s.Fetch(t.Context(), ada.String(), 5, time.Time{}); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
	}
}
