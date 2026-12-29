package session

import (
	"errors"
	"slices"
	"testing"

	"github.com/marcowork2/wa-bridge/internal/content"
)

func TestSendFileIsStored(t *testing.T) {
	f := &fake{}
	s, a, _ := setup(t, f, true)
	if id, err := s.SendFile(t.Context(), bob, content.File{Name: "a.pdf", Data: []byte("%PDF-")}); err != nil || id != "SENT" {
		t.Errorf("got %q, %v", id, err)
	}
	if got := texts(t, a, bob); !slices.Equal(got, []string{"[document] a.pdf"}) || f.sent[0].GetDocumentMessage().GetURL() != "u" {
		t.Errorf("stored %q, sent %v", got, f.sent)
	}
}

func TestSendFileFailures(t *testing.T) {
	f := &fake{uploadErr: errBroken}
	s, a, _ := setup(t, f, true)
	if _, err := s.SendFile(t.Context(), ada, content.File{Name: "empty"}); err == nil {
		t.Error("an empty file was accepted")
	}
	if _, err := s.SendFile(t.Context(), ada, content.File{Name: "a", Data: []byte("x")}); !errors.Is(err, errBroken) {
		t.Errorf("upload: %v", err)
	}
	if len(f.sent) != 0 || len(texts(t, a, ada)) != 0 {
		t.Errorf("sent %v", f.sent)
	}
}
