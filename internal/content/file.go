package content

import (
	"net/http"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

// File is a file to send.
type File struct {
	Name    string
	Caption string
	Data    []byte
}

func (f File) mime() string { return http.DetectContentType(f.Data) }

func (f File) isPhoto() bool {
	return f.mime() == "image/jpeg" || f.mime() == "image/png"
}

// MediaType tells WhatsApp how to store the file. JPEG and PNG files are
// photos, everything else is a document.
func (f File) MediaType() whatsmeow.MediaType {
	if f.isPhoto() {
		return whatsmeow.MediaImage
	}
	return whatsmeow.MediaDocument
}

// Message builds the message for a file that was uploaded.
func (f File) Message(up whatsmeow.UploadResponse) *waE2E.Message {
	var caption *string
	if f.Caption != "" {
		caption = proto.String(f.Caption)
	}
	if f.isPhoto() {
		return &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
			URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey,
			FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: &up.FileLength,
			Mimetype: proto.String(f.mime()), Caption: caption,
		}}
	}
	return &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
		URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey,
		FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: &up.FileLength,
		Mimetype: proto.String(f.mime()), Caption: caption,
		FileName: proto.String(f.Name), Title: proto.String(f.Name),
	}}
}
