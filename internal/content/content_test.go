package content

import (
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func photo() *waE2E.Message {
	return &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("boat")}}
}

func document(name string) *waE2E.Message {
	return &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{FileName: &name}}
}

func wrap(m *waE2E.Message) *waE2E.FutureProofMessage {
	return &waE2E.FutureProofMessage{Message: m}
}

func TestText(t *testing.T) {
	for name, tc := range map[string]struct {
		in   *waE2E.Message
		want string
	}{
		"nil":        {nil, ""},
		"empty":      {&waE2E.Message{}, ""},
		"plain":      {&waE2E.Message{Conversation: proto.String("hi")}, "hi"},
		"extended":   {&waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("link")}}, "link"},
		"photo":      {photo(), "[photo] boat"},
		"video":      {&waE2E.Message{VideoMessage: &waE2E.VideoMessage{}}, "[video]"},
		"document":   {document("a.pdf"), "[document] a.pdf"},
		"audio":      {&waE2E.Message{AudioMessage: &waE2E.AudioMessage{}}, "[audio]"},
		"sticker":    {&waE2E.Message{StickerMessage: &waE2E.StickerMessage{}}, "[sticker]"},
		"contact":    {&waE2E.Message{ContactMessage: &waE2E.ContactMessage{DisplayName: proto.String("Ada")}}, "[contact] Ada"},
		"location":   {&waE2E.Message{LocationMessage: &waE2E.LocationMessage{Name: proto.String("Dam")}}, "[location] Dam"},
		"reaction":   {&waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{Text: proto.String("👍")}}, "[reaction] 👍"},
		"unreaction": {&waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{}}, ""},
		"ephemeral":  {&waE2E.Message{EphemeralMessage: wrap(photo())}, "[photo] boat"},
		"view once":  {&waE2E.Message{ViewOnceMessage: wrap(photo())}, "[photo] boat"},
		"captioned":  {&waE2E.Message{DocumentWithCaptionMessage: wrap(document("b.pdf"))}, "[document] b.pdf"},
	} {
		if got := Text(tc.in); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestMedia(t *testing.T) {
	for name, tc := range map[string]struct {
		in   *waE2E.Message
		want string
	}{
		"photo":     {photo(), ".jpg"},
		"video":     {&waE2E.Message{VideoMessage: &waE2E.VideoMessage{}}, ".mp4"},
		"audio":     {&waE2E.Message{AudioMessage: &waE2E.AudioMessage{}}, ".ogg"},
		"sticker":   {&waE2E.Message{StickerMessage: &waE2E.StickerMessage{}}, ".webp"},
		"pdf":       {document("Report.PDF"), ".pdf"},
		"no ext":    {document("report"), ".bin"},
		"dot":       {document("report."), ".bin"},
		"path":      {document(`x./..\evil`), ".bin"},
		"stream":    {document("x.txt:evil"), ".bin"},
		"long":      {document("x.averylongextension"), ".bin"},
		"ephemeral": {&waE2E.Message{EphemeralMessage: wrap(photo())}, ".jpg"},
	} {
		if m, ext := Media(tc.in); m == nil || ext != tc.want {
			t.Errorf("%s: got %v, %q, want %q", name, m, ext, tc.want)
		}
	}
	for _, m := range []*waE2E.Message{nil, {}, {Conversation: proto.String("hi")}} {
		if got, _ := Media(m); got != nil {
			t.Errorf("%v has media", m)
		}
	}
}
