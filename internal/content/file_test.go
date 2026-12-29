package content

import (
	"testing"

	"go.mau.fi/whatsmeow"
)

func TestFileBecomesAPhotoOrADocument(t *testing.T) {
	up := whatsmeow.UploadResponse{URL: "u", MediaKey: []byte{1}, FileLength: 4}
	png := File{Name: "a.txt", Caption: "look", Data: []byte("\x89PNG\r\n\x1a\n")}
	if png.MediaType() != whatsmeow.MediaImage {
		t.Error("the content decides, not the name")
	}
	if m := png.Message(up).GetImageMessage(); m.GetCaption() != "look" || m.GetURL() != "u" || m.GetMimetype() != "image/png" {
		t.Errorf("photo = %v", m)
	}
	pdf := File{Name: "a.pdf", Data: []byte("%PDF-1.7")}
	if pdf.MediaType() != whatsmeow.MediaDocument {
		t.Error("a PDF is a document")
	}
	m := pdf.Message(up).GetDocumentMessage()
	if m.Caption != nil || m.GetFileName() != "a.pdf" || m.GetMimetype() != "application/pdf" || m.GetFileLength() != 4 {
		t.Errorf("document = %v", m)
	}
}
