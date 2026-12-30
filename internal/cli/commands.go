package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/marcowork2/wa-bridge/internal/archive"
	"github.com/marcowork2/wa-bridge/internal/demo"
	"github.com/marcowork2/wa-bridge/internal/safetext"
	"github.com/marcowork2/wa-bridge/internal/session"
)

const minute = "2006-01-02 15:04"

func (a *App) version(_ context.Context, fs *flag.FlagSet, args []string) error {
	if err := parse(fs, args); err != nil {
		return err
	}
	a.printf("%s\n", a.Version)
	return nil
}

func (a *App) demo(ctx context.Context, fs *flag.FlagSet, args []string) error {
	if err := parse(fs, args); err != nil {
		return err
	}
	return a.withArchive(ctx, func(store *archive.Archive) error {
		if err := demo.Fill(ctx, store); err != nil {
			return err
		}
		a.printf("invented chats added; try: wa chats\n")
		return nil
	})
}

func (a *App) login(ctx context.Context, fs *flag.FlagSet, args []string) error {
	png := fs.String("png", "", "also write the QR code to this `file`")
	phone := fs.String("phone", "", "show a code to type on the phone with this `number`, instead of a QR code")
	if err := parse(fs, args); err != nil {
		return err
	}
	const history = 2 * time.Minute // the first delivery comes in parts
	if *phone != "" {
		if *png != "" {
			return usageError{"-phone needs no QR code, so leave out -png"}
		}
		jid, err := session.ParseRecipient(*phone)
		if err != nil || !strings.HasPrefix(*phone, "+") {
			return usageError{fmt.Sprintf("%q is not a phone number; write it like +31612345678", *phone)}
		}
		return a.withLink(ctx, func(link Link, _ *archive.Archive) error {
			return link.LoginWithCode(ctx, history, jid, a.showCode)
		})
	}
	err := a.withLink(ctx, func(link Link, _ *archive.Archive) error {
		return link.Login(ctx, history, func(code string) error { return a.showQR(code, *png) })
	})
	if *png != "" {
		if e := os.Remove(*png); e != nil && !errors.Is(e, os.ErrNotExist) {
			err = errors.Join(err, e)
		}
	}
	return err
}

func (a *App) showCode(code string) error {
	a.printf("Code: %s\nOn your phone: WhatsApp > Settings > Linked devices > Link a device > Link with phone number instead\n", code)
	return nil
}

func (a *App) showQR(code, png string) error {
	qr, err := qrcode.New(code, qrcode.Low)
	if err != nil {
		return err
	}
	if png != "" {
		const size = 512
		data, err := qr.PNG(size)
		if err != nil {
			return err
		}
		if err := os.WriteFile(png, data, onlyOwnerFile); err != nil {
			return err
		}
	}
	a.printf("%s\nOn your phone: WhatsApp > Settings > Linked devices > Link a device\n", qr.ToSmallString(false))
	return nil
}

func (a *App) sync(ctx context.Context, fs *flag.FlagSet, args []string) error {
	follow := fs.Bool("follow", false, "keep receiving until you press Ctrl-C")
	if err := parse(fs, args); err != nil {
		return err
	}
	const defaultSeconds = 60
	seconds, err := count(fs.Arg(0), defaultSeconds)
	if err != nil {
		return err
	}
	if *follow {
		seconds = 0
	}
	return a.withLink(ctx, func(link Link, _ *archive.Archive) error {
		return link.Sync(ctx, time.Duration(seconds)*time.Second)
	})
}

func (a *App) chats(ctx context.Context, fs *flag.FlagSet, args []string) error {
	asJSON := jsonFlag(fs)
	if err := parse(fs, args); err != nil {
		return err
	}
	return a.withArchive(ctx, func(store *archive.Archive) error {
		chats, err := store.Chats(ctx, strings.Join(fs.Args(), " "))
		if err != nil {
			return err
		}
		if *asJSON {
			return a.printJSON(chats)
		}
		for _, c := range chats {
			a.printf("%s | %s | %d messages | last %s\n", safetext.Line(c.Name), c.JID, c.Count, c.Last.Format(minute))
		}
		return nil
	})
}

func (a *App) read(ctx context.Context, fs *flag.FlagSet, args []string) error {
	asJSON := jsonFlag(fs)
	if err := parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return usageError{"which chat?"}
	}
	const defaultMessages = 30
	n, err := count(fs.Arg(1), defaultMessages)
	if err != nil {
		return err
	}
	return a.withArchive(ctx, func(store *archive.Archive) error {
		chat, err := store.FindChat(ctx, fs.Arg(0))
		if err != nil {
			return err
		}
		ms, err := store.Latest(ctx, chat.JID, n)
		if err != nil {
			return err
		}
		if *asJSON {
			return a.printJSON(ms)
		}
		a.printf("== %s (%s)\n", safetext.Line(chat.Name), chat.JID)
		for _, m := range ms {
			a.printf("[%s] %s: %s\n", m.Time.Format(minute), author(m), safetext.Block(m.Text))
		}
		return nil
	})
}

func (a *App) search(ctx context.Context, fs *flag.FlagSet, args []string) error {
	asJSON := jsonFlag(fs)
	in := fs.String("chat", "", "search only this chat")
	n := fs.Int("n", 30, "largest number of messages")
	if err := parse(fs, args); err != nil {
		return err
	}
	text := strings.Join(fs.Args(), " ")
	if text == "" || *n < 1 {
		return usageError{"which text, and at least one message?"}
	}
	return a.withArchive(ctx, func(store *archive.Archive) error {
		jid := ""
		if *in != "" {
			chat, err := store.FindChat(ctx, *in)
			if err != nil {
				return err
			}
			jid = chat.JID
		}
		ms, err := store.Search(ctx, text, jid, *n)
		if err != nil {
			return err
		}
		if *asJSON {
			return a.printJSON(ms)
		}
		names, err := chatNames(ctx, store)
		if err != nil {
			return err
		}
		for _, m := range ms {
			a.printf("[%s] %s | %s: %s\n", m.Time.Format(minute), names[m.Chat], author(m), safetext.Block(m.Text))
		}
		return nil
	})
}

// chatNames gives every chat a name to print, or its JID.
func chatNames(ctx context.Context, store *archive.Archive) (map[string]string, error) {
	chats, err := store.Chats(ctx, "")
	names := make(map[string]string, len(chats))
	for _, c := range chats {
		names[c.JID] = c.JID
		if name := safetext.Line(c.Name); name != "" {
			names[c.JID] = name
		}
	}
	return names, err
}

func (a *App) send(ctx context.Context, fs *flag.FlagSet, args []string) error {
	if err := parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() < 2 {
		return usageError{"who gets the message, and what is the text?"}
	}
	return a.withLink(ctx, func(link Link, _ *archive.Archive) error {
		to, err := link.Recipient(fs.Arg(0))
		if err != nil {
			return err
		}
		id, err := link.SendText(ctx, to, strings.Join(fs.Args()[1:], " "))
		if err != nil {
			return err
		}
		a.printf("sent to %s, id %s\n", to, id)
		return nil
	})
}

func (a *App) logout(ctx context.Context, fs *flag.FlagSet, args []string) error {
	if err := parse(fs, args); err != nil {
		return err
	}
	return a.withLink(ctx, func(link Link, _ *archive.Archive) error { return link.Logout(ctx) })
}

// author returns the name to print before a message.
func author(m archive.Message) string {
	if m.FromMe {
		return "me"
	}
	if name := safetext.Line(m.PushName); name != "" {
		return name
	}
	return m.Sender
}

// count reads an optional positive number.
func count(s string, fallback int) (int, error) {
	if s == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, usageError{fmt.Sprintf("%q is not a positive number", s)}
	}
	return n, nil
}

func (a *App) fetch(ctx context.Context, fs *flag.FlagSet, args []string) error {
	gap := fs.Bool("gap", false, "ask for the latest messages instead, to fill a gap")
	if err := parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return usageError{"which chat?"}
	}
	const defaultMessages = 50
	n, err := count(fs.Arg(1), defaultMessages)
	if err != nil {
		return err
	}
	var before time.Time
	if *gap {
		before = time.Now()
	}
	return a.withLink(ctx, func(link Link, store *archive.Archive) error {
		chat, err := store.FindChat(ctx, fs.Arg(0))
		if err != nil {
			return err
		}
		got, err := link.Fetch(ctx, chat.JID, n, before)
		if err != nil {
			return err
		}
		a.printf("received %d messages\n", got)
		return nil
	})
}
