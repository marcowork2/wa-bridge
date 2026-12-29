package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/marcowork2/wa-bridge/internal/archive"
	"github.com/marcowork2/wa-bridge/internal/content"
	"github.com/marcowork2/wa-bridge/internal/safetext"
)

// maxFile is the largest file to send. The whole file is encrypted in memory.
const maxFile = 100 << 20

// Rights of new folders and files.
const (
	onlyOwnerDir  = 0o700
	onlyOwnerFile = 0o600
)

func (a *App) sendFile(ctx context.Context, fs *flag.FlagSet, args []string) error {
	if err := parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() < 2 {
		return usageError{"who gets the file, and which file?"}
	}
	file, err := load(fs.Arg(1))
	if err != nil {
		return err
	}
	file.Caption = strings.Join(fs.Args()[2:], " ")
	return a.withLink(ctx, func(link Link, _ *archive.Archive) error {
		to, err := link.Recipient(fs.Arg(0))
		if err != nil {
			return err
		}
		id, err := link.SendFile(ctx, to, file)
		if err != nil {
			return err
		}
		a.printf("sent %s to %s, id %s\n", file.Name, to, id)
		return nil
	})
}

// load reads a file, after checking that it can be sent.
func load(path string) (content.File, error) {
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return content.File{}, err
	case !info.Mode().IsRegular():
		return content.File{}, fmt.Errorf("%s is not a file", path)
	case info.Size() == 0:
		return content.File{}, errors.New("the file is empty")
	case info.Size() > maxFile:
		return content.File{}, fmt.Errorf("the file is %d MB, the limit is %d MB", info.Size()>>20, maxFile>>20)
	}
	data, err := os.ReadFile(path) //nolint:gosec // the user chooses which file to send
	if err != nil {
		return content.File{}, err
	}
	return content.File{Name: filepath.Base(path), Data: data}, nil
}

func (a *App) media(ctx context.Context, fs *flag.FlagSet, args []string) error {
	if err := parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return usageError{"which chat?"}
	}
	const defaultFiles = 10
	n, err := count(fs.Arg(1), defaultFiles)
	if err != nil {
		return err
	}
	return a.withLink(ctx, func(link Link, store *archive.Archive) error {
		chat, err := store.FindChat(ctx, fs.Arg(0))
		if err != nil {
			return err
		}
		ms, err := store.WithMedia(ctx, chat.JID, n)
		if err != nil {
			return err
		}
		if len(ms) == 0 {
			return errors.New("the archive has no media of this chat")
		}
		dir := filepath.Join(a.Dir, "media", mediaFolder(chat))
		if err := os.MkdirAll(dir, onlyOwnerDir); err != nil {
			return err
		}
		return link.Download(ctx, ms, func(m archive.Message, ext string, data []byte) error {
			return a.store(dir, m, ext, data)
		})
	})
}

// mediaFolder has the name for people and the JID, because two chats can have
// the same name.
func mediaFolder(c archive.Chat) string {
	id := safetext.FileName(c.JID, "chat")
	return strings.TrimSpace(safetext.FileName(c.Name, "") + " " + id)
}

// store writes one file. The sender chose the ID of the message, so it is
// cleaned as well. A file that exists is kept.
func (a *App) store(dir string, m archive.Message, ext string, data []byte) error {
	name := m.Time.Format("2006-01-02_150405") + "_" + safetext.FileName(m.ID, "message") + ext
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, onlyOwnerFile) //nolint:gosec // every part of the name was cleaned
	if errors.Is(err, os.ErrExist) {
		a.printf("kept %s\n", path)
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		return errors.Join(err, os.Remove(path)) // half a file would be kept next time
	}
	a.printf("saved %s\n", path)
	return nil
}
