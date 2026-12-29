package session

import (
	"context"
	"errors"
	"fmt"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"

	"github.com/marcowork2/wa-bridge/internal/archive"
	"github.com/marcowork2/wa-bridge/internal/content"
)

// SendFile sends a photo or a document and returns the ID of the message.
func (s *Session) SendFile(ctx context.Context, to types.JID, f content.File) (string, error) {
	if len(f.Data) == 0 {
		return "", errors.New("the file is empty")
	}
	var id string
	err := s.connected(ctx, func() error {
		up, err := s.client.Upload(ctx, f.Data, f.MediaType())
		if err != nil {
			return fmt.Errorf("upload: %w", err)
		}
		id, err = s.send(ctx, to, f.Message(up))
		return err
	})
	return id, err
}

// Download gets the media of the given messages and passes each file to store.
// It goes on after a failure and reports all failures at the end.
func (s *Session) Download(ctx context.Context, ms []archive.Message, store func(m archive.Message, ext string, data []byte) error) error {
	return s.connected(ctx, func() error {
		var failed []error
		for _, m := range ms {
			if err := s.download(ctx, m, store); err != nil {
				failed = append(failed, fmt.Errorf("message %q: %w", m.ID, err))
			}
		}
		return errors.Join(failed...)
	})
}

func (s *Session) download(ctx context.Context, m archive.Message, store func(archive.Message, string, []byte) error) error {
	var raw waE2E.Message
	if err := proto.Unmarshal(m.Raw, &raw); err != nil {
		return fmt.Errorf("read the stored message: %w", err)
	}
	media, ext := content.Media(&raw)
	if media == nil {
		return nil // for example a contact
	}
	data, err := s.client.Download(ctx, media)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	return store(m, ext, data)
}
