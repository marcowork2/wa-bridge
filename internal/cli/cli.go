// Package cli is the command line of wa.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.mau.fi/whatsmeow/types"

	"github.com/marcowork2/wa-bridge/internal/archive"
	"github.com/marcowork2/wa-bridge/internal/content"
	"github.com/marcowork2/wa-bridge/internal/safetext"
	"github.com/marcowork2/wa-bridge/internal/session"
)

// ArchiveFile holds the messages.
const ArchiveFile = "messages.db"

// Exit codes of the program.
const (
	exitOK = iota
	exitFailure
	exitUsage
)

// Link is what the commands need from a WhatsApp session.
type Link interface {
	Login(ctx context.Context, history time.Duration, show func(code string) error) error
	LoginWithCode(ctx context.Context, history time.Duration, phone types.JID, show func(code string) error) error
	Sync(ctx context.Context, d time.Duration) error
	Recipient(to string) (types.JID, error)
	SendText(ctx context.Context, to types.JID, text string) (string, error)
	SendFile(ctx context.Context, to types.JID, f content.File) (string, error)
	Download(ctx context.Context, ms []archive.Message, store func(m archive.Message, ext string, data []byte) error) error
	Fetch(ctx context.Context, chat string, count int, before time.Time) (int, error)
	Logout(ctx context.Context) error
}

// App runs commands.
type App struct {
	Out, Err io.Writer
	// Dir is the folder with the link and the messages.
	Dir      string
	Version  string
	LogLevel string
	// OpenLink replaces the real WhatsApp session in tests.
	OpenLink func(context.Context, *archive.Archive) (Link, func() error, error)
	// MCPTransport replaces standard input and output in tests.
	MCPTransport mcp.Transport
}

type command struct {
	name, args, help string
	run              func(*App, context.Context, *flag.FlagSet, []string) error
}

func commands() []command {
	return []command{
		{"login", "[-png file | -phone number]", "link a phone with a QR code or a typed code", (*App).login},
		{"sync", "[-follow] [seconds]", "receive messages (default 60 seconds)", (*App).sync},
		{"chats", "[-json] [text]", "list chats, latest first", (*App).chats},
		{"read", "[-json] <chat> [n]", "show the last n messages (default 30)", (*App).read},
		{"search", "[-json] [-chat chat] [-n number] <text>", "find messages (default the last 30)", (*App).search},
		{"send", "<recipient> <text>", "send a message", (*App).send},
		{"sendfile", "<recipient> <file> [caption]", "send a photo or a document", (*App).sendFile},
		{"media", "<chat> [n]", "download the last n photos and files (default 10)", (*App).media},
		{"fetch", "[-gap] <chat> [n]", "ask the phone for n older messages (default 50)", (*App).fetch},
		{"mcp", "[-allow-send recipient]", "let an AI assistant read the archive, over MCP", (*App).serveMCP},
		{"demo", "", "fill an empty data folder with invented chats", (*App).demo},
		{"logout", "", "remove the link; stored messages stay", (*App).logout},
		{"version", "", "show the version", (*App).version},
	}
}

// usageError means that the command line is wrong.
type usageError struct{ reason string }

func (e usageError) Error() string { return e.reason }

// Run executes one command and returns the exit code of the program.
func (a *App) Run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		a.usage(a.Err)
		return exitUsage
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.usage(a.Out)
		return exitOK
	}
	for _, c := range commands() {
		if c.name == args[0] {
			return a.exitCode(c, c.run(a, ctx, a.flags(c), args[1:]))
		}
	}
	a.warnf("unknown command %q; run: wa help", args[0])
	return exitUsage
}

func (a *App) exitCode(c command, err error) int {
	var wrong usageError
	var many *archive.AmbiguousError
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
		return exitOK
	case errors.As(err, &wrong):
		a.warnf("%s\nusage: wa %s %s", wrong.reason, c.name, c.args)
		return exitUsage
	case errors.As(err, &many):
		a.warnf("%v; use the full name or the JID:", many)
		for _, chat := range many.Chats {
			a.warnf("  %s | %s", safetext.Line(chat.Name), chat.JID)
		}
	default:
		a.warnf("wa %s: %v", c.name, err)
	}
	return exitFailure
}

func (a *App) flags(c command) *flag.FlagSet {
	fs := flag.NewFlagSet(c.name, flag.ContinueOnError)
	fs.SetOutput(a.Err)
	fs.Usage = func() {
		a.warnf("usage: wa %s %s\n%s", c.name, c.args, c.help)
		fs.PrintDefaults()
	}
	return fs
}

func parse(fs *flag.FlagSet, args []string) error {
	err := fs.Parse(args)
	if err == nil || errors.Is(err, flag.ErrHelp) {
		return err
	}
	return usageError{"check the options"}
}

func (a *App) usage(w io.Writer) {
	_, _ = fmt.Fprint(w, "wa - WhatsApp from the command line\n\nusage: wa <command> [options]\n\n")
	for _, c := range commands() {
		_, _ = fmt.Fprintf(w, "  %-38s %s\n", strings.TrimSpace(c.name+" "+c.args), c.help)
	}
	_, _ = fmt.Fprintf(w, "\nData folder: %s (change it with WA_DIR)\n", a.Dir)
}

func (a *App) printf(format string, args ...any) { _, _ = fmt.Fprintf(a.Out, format, args...) }
func (a *App) warnf(format string, args ...any)  { _, _ = fmt.Fprintf(a.Err, format+"\n", args...) }

// withArchive runs fn with the stored messages. It needs no network.
func (a *App) withArchive(ctx context.Context, fn func(*archive.Archive) error) error {
	if err := os.MkdirAll(a.Dir, onlyOwnerDir); err != nil {
		return fmt.Errorf("make the data folder: %w", err)
	}
	store, err := archive.Open(ctx, filepath.Join(a.Dir, ArchiveFile))
	if err != nil {
		return err
	}
	return errors.Join(fn(store), store.Close())
}

// withLink runs fn with a WhatsApp session.
func (a *App) withLink(ctx context.Context, fn func(Link, *archive.Archive) error) error {
	return a.withArchive(ctx, func(store *archive.Archive) error {
		open := a.OpenLink
		if open == nil {
			open = a.openSession
		}
		link, closeLink, err := open(ctx, store)
		if err != nil {
			return err
		}
		return errors.Join(fn(link, store), closeLink())
	})
}

func (a *App) openSession(ctx context.Context, store *archive.Archive) (Link, func() error, error) {
	s, closeLink, err := session.Open(ctx, a.Dir, store, a.Err, a.LogLevel)
	if err != nil {
		return nil, nil, err
	}
	return s, closeLink, nil
}
