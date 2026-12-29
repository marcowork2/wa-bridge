// Package content translates between WhatsApp messages and plain text.
package content

import (
	"path/filepath"
	"strings"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
)

// Text describes a message in plain text. Media becomes a label such as
// "[photo] caption". The result is empty for messages without content.
func Text(m *waE2E.Message) string {
	switch {
	case m == nil:
		return ""
	case m.GetConversation() != "":
		return m.GetConversation()
	case m.GetExtendedTextMessage() != nil:
		return m.GetExtendedTextMessage().GetText()
	case m.GetImageMessage() != nil:
		return label("photo", m.GetImageMessage().GetCaption())
	case m.GetVideoMessage() != nil:
		return label("video", m.GetVideoMessage().GetCaption())
	case m.GetDocumentMessage() != nil:
		d := m.GetDocumentMessage()
		return label("document", strings.TrimSpace(d.GetFileName()+" "+d.GetCaption()))
	case m.GetAudioMessage() != nil:
		return label("audio", "")
	case m.GetStickerMessage() != nil:
		return label("sticker", "")
	case m.GetContactMessage() != nil:
		return label("contact", m.GetContactMessage().GetDisplayName())
	case m.GetLocationMessage() != nil:
		return label("location", m.GetLocationMessage().GetName())
	case m.GetReactionMessage() != nil:
		return reaction(m.GetReactionMessage().GetText())
	}
	return Text(wrapped(m))
}

func label(kind, text string) string {
	return strings.TrimSpace("[" + kind + "] " + text)
}

func reaction(emoji string) string {
	if emoji == "" {
		return "" // the reaction was taken back
	}
	return label("reaction", emoji)
}

// wrapped returns the message inside a message, or nil.
func wrapped(m *waE2E.Message) *waE2E.Message {
	for _, w := range []*waE2E.FutureProofMessage{
		m.GetEphemeralMessage(), m.GetViewOnceMessage(), m.GetViewOnceMessageV2(),
		m.GetDocumentWithCaptionMessage(),
	} {
		if w.GetMessage() != nil {
			return w.GetMessage()
		}
	}
	return nil
}

// Media returns the part of a message that can be downloaded and a file
// extension for it. The first result is nil when there is none.
func Media(m *waE2E.Message) (whatsmeow.DownloadableMessage, string) {
	switch {
	case m == nil:
		return nil, ""
	case m.GetImageMessage() != nil:
		return m.GetImageMessage(), ".jpg"
	case m.GetVideoMessage() != nil:
		return m.GetVideoMessage(), ".mp4"
	case m.GetAudioMessage() != nil:
		return m.GetAudioMessage(), ".ogg"
	case m.GetStickerMessage() != nil:
		return m.GetStickerMessage(), ".webp"
	case m.GetDocumentMessage() != nil:
		return m.GetDocumentMessage(), extension(m.GetDocumentMessage().GetFileName())
	}
	return Media(wrapped(m))
}

// extension returns the extension of a name chosen by the sender, or ".bin"
// when it is not a short run of letters and digits.
func extension(name string) string {
	const maxLen = 10
	ext := strings.ToLower(filepath.Ext(name))
	if len(ext) < 2 || len(ext) > maxLen {
		return ".bin"
	}
	for _, r := range ext[1:] {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return ".bin"
		}
	}
	return ext
}
