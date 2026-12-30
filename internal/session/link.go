package session

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"

	"github.com/marcowork2/wa-bridge/internal/archive"
	"github.com/marcowork2/wa-bridge/internal/sqlitefile"
)

// LinkFile holds the keys of the link. Who has it can use the account.
const LinkFile = "wa.db"

// lockFile is locked while a program uses the link. It holds no data.
const lockFile = "wa.lock"

// Open returns a session for the link in dir, and a function that closes it.
// Only one program at a time can have it, others get ErrInUse. It makes no
// connection yet. The level is that of the library's own log:
// DEBUG, INFO, WARN or ERROR.
func Open(ctx context.Context, dir string, a *archive.Archive, log io.Writer, level string) (*Session, func() error, error) {
	unlock, err := sqlitefile.Lock(ctx, filepath.Join(dir, lockFile))
	if errors.Is(err, sqlitefile.ErrLocked) {
		return nil, nil, ErrInUse
	}
	if err != nil {
		return nil, nil, err
	}
	s, closeLink, err := open(ctx, dir, a, log, level)
	if err != nil {
		return nil, nil, errors.Join(err, unlock())
	}
	return s, func() error { return errors.Join(closeLink(), unlock()) }, nil
}

func open(ctx context.Context, dir string, a *archive.Archive, log io.Writer, level string) (*Session, func() error, error) {
	db, err := sqlitefile.Open(filepath.Join(dir, LinkFile))
	if err != nil {
		return nil, nil, err
	}
	dev, err := loadDevice(ctx, db, newLogger(log, level))
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("open the link: %w", err), db.Close())
	}
	client := whatsmeow.NewClient(dev, newLogger(log, level))
	return New(client, device{dev}, a, log), db.Close, nil
}

func loadDevice(ctx context.Context, db *sql.DB, log logger) (*store.Device, error) {
	container := sqlstore.NewWithDB(db, "sqlite", log)
	if err := container.Upgrade(ctx); err != nil {
		return nil, err
	}
	return container.GetFirstDevice(ctx)
}

type device struct{ store *store.Device }

func (d device) Self() (types.JID, bool) {
	if d.store.ID == nil {
		return types.JID{}, false
	}
	return d.store.ID.ToNonAD(), true
}

func (d device) ContactName(ctx context.Context, jid types.JID) string {
	if d.store.Contacts == nil {
		return ""
	}
	c, err := d.store.Contacts.GetContact(ctx, jid)
	if err != nil || !c.Found {
		return ""
	}
	for _, name := range []string{c.FullName, c.FirstName, c.BusinessName, c.PushName} {
		if name != "" {
			return name
		}
	}
	return ""
}
