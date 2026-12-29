package session

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"

	"github.com/marcowork2/wa-bridge/internal/archive"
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

func TestDownload(t *testing.T) {
	photo, err := proto.Marshal(&waE2E.Message{ImageMessage: &waE2E.ImageMessage{}})
	if err != nil {
		t.Fatal(err)
	}
	ms := []archive.Message{{ID: "bad", Raw: []byte{0xff}}, {ID: "none"}, {ID: "photo", Raw: photo}}
	var stored []string
	keep := func(m archive.Message, ext string, data []byte) error {
		stored = append(stored, m.ID+ext+":"+string(data))
		return nil
	}
	s, _, _ := setup(t, &fake{}, true)
	if err := s.Download(t.Context(), ms, keep); err == nil || !strings.Contains(err.Error(), `"bad"`) {
		t.Errorf("err = %v", err)
	}
	if !slices.Equal(stored, []string{"photo.jpg:data"}) {
		t.Errorf("stored %q", stored)
	}
	s, _, _ = setup(t, &fake{downloadErr: errBroken}, true)
	if err := s.Download(t.Context(), ms[2:], keep); !errors.Is(err, errBroken) {
		t.Errorf("err = %v", err)
	}
}
