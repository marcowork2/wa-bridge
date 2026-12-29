// Package archive keeps messages in a local SQLite database.
package archive

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/marcowork2/wa-bridge/internal/sqlitefile"
)

// Deleted replaces the text of a message that its sender took back.
const Deleted = "[deleted]"

// Message is one stored message.
type Message struct {
	ID       string    `json:"id"`
	Chat     string    `json:"chat"`
	Sender   string    `json:"sender"`
	PushName string    `json:"sender_name,omitempty"`
	Time     time.Time `json:"time"`
	FromMe   bool      `json:"from_me"`
	Text     string    `json:"text"`
	// Raw is the original message, kept only when it has media to download.
	Raw []byte `json:"-"`
}

// Chat is one conversation.
type Chat struct {
	JID   string    `json:"jid"`
	Name  string    `json:"name"`
	Last  time.Time `json:"last"`
	Count int       `json:"messages"`
}

// ErrNoChat means that no chat matches.
var ErrNoChat = errors.New("no chat matches")

// AmbiguousError means that more than one chat matches.
type AmbiguousError struct {
	Query string
	Chats []Chat
}

func (e *AmbiguousError) Error() string {
	return fmt.Sprintf("%d chats match %q", len(e.Chats), e.Query)
}

// Archive is the database with messages.
type Archive struct{ db *sql.DB }

// migrations are applied once and in order. Never change one after a release.
var migrations = []string{
	`create table if not exists messages(
		id text, chat text, sender text, push_name text, ts integer,
		from_me integer, text text, raw blob, primary key(chat, id));
	create table if not exists chat_names(chat text primary key, name text);`,
	`create index if not exists messages_by_time on messages(chat, ts);`,
}

// Open opens the archive at path, creates it if needed, and updates its layout.
func Open(ctx context.Context, path string) (*Archive, error) {
	db, err := sqlitefile.Open(path)
	if err != nil {
		return nil, err
	}
	a := &Archive{db: db}
	if err := a.migrate(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("prepare archive: %w", err), db.Close())
	}
	return a, nil
}

// Close closes the database.
func (a *Archive) Close() error { return a.db.Close() }

func (a *Archive) migrate(ctx context.Context) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // does nothing after a commit
	var version int
	if err := tx.QueryRowContext(ctx, `pragma user_version`).Scan(&version); err != nil {
		return err
	}
	if version > len(migrations) {
		return fmt.Errorf("layout %d is from a newer version of wa", version)
	}
	for ; version < len(migrations); version++ {
		if _, err := tx.ExecContext(ctx, migrations[version]); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`pragma user_version = %d`, version)); err != nil {
		return err
	}
	return tx.Commit()
}

// Save stores a message. Saving it again keeps the stored text and adds the
// media data if that was missing.
func (a *Archive) Save(ctx context.Context, m Message) error {
	_, err := a.db.ExecContext(ctx, `
		insert into messages(id, chat, sender, push_name, ts, from_me, text, raw)
		values(?, ?, ?, ?, ?, ?, ?, ?)
		on conflict(chat, id) do update set
			raw = case when text = ? then null else coalesce(excluded.raw, raw) end`,
		m.ID, m.Chat, m.Sender, m.PushName, m.Time.Unix(), m.FromMe, m.Text, m.Raw, Deleted)
	if err != nil {
		return fmt.Errorf("save message: %w", err)
	}
	return nil
}

// Edit replaces the text of a message, if sender wrote it.
func (a *Archive) Edit(ctx context.Context, chat, id, sender, text string) error {
	_, err := a.db.ExecContext(ctx,
		`update messages set text = ? where chat = ? and id = ? and sender = ? and text <> ?`,
		text, chat, id, sender, Deleted)
	if err != nil {
		return fmt.Errorf("edit message: %w", err)
	}
	return nil
}

// Delete removes the content of a message, if sender wrote it.
func (a *Archive) Delete(ctx context.Context, chat, id, sender string) error {
	_, err := a.db.ExecContext(ctx,
		`update messages set text = ?, raw = null where chat = ? and id = ? and sender = ?`,
		Deleted, chat, id, sender)
	if err != nil {
		return fmt.Errorf("delete message: %w", err)
	}
	return nil
}

// SetName stores the name of a chat. An empty name changes nothing.
func (a *Archive) SetName(ctx context.Context, chat, name string) error {
	if name == "" {
		return nil
	}
	if _, err := a.db.ExecContext(ctx,
		`insert or replace into chat_names(chat, name) values(?, ?)`, chat, name); err != nil {
		return fmt.Errorf("save chat name: %w", err)
	}
	return nil
}

// Chats lists the chats whose name or JID contains query, latest first.
func (a *Archive) Chats(ctx context.Context, query string) ([]Chat, error) {
	rows, err := a.db.QueryContext(ctx, `
		select m.chat, max(m.ts), count(*), coalesce(
			(select nullif(n.name, '') from chat_names n where n.chat = m.chat),
			(select p.push_name from messages p
				where p.chat = m.chat and p.from_me = 0 and p.push_name <> ''
				order by p.ts desc limit 1),
			'')
		from messages m group by m.chat order by max(m.ts) desc, m.chat`)
	if err != nil {
		return nil, fmt.Errorf("list chats: %w", err)
	}
	defer func() { _ = rows.Close() }()
	query = strings.ToLower(query)
	chats := []Chat{}
	for rows.Next() {
		var c Chat
		var last int64
		if err := rows.Scan(&c.JID, &last, &c.Count, &c.Name); err != nil {
			return nil, fmt.Errorf("list chats: %w", err)
		}
		c.Last = time.Unix(last, 0)
		if strings.Contains(strings.ToLower(c.Name+"\n"+c.JID), query) {
			chats = append(chats, c)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list chats: %w", err)
	}
	return chats, nil
}

// FindChat returns the one chat that query means: an exact JID, else an exact
// name, else a part of either. It never guesses between two chats.
func (a *Archive) FindChat(ctx context.Context, query string) (Chat, error) {
	if strings.TrimSpace(query) == "" {
		return Chat{}, fmt.Errorf("%w: the name is empty", ErrNoChat)
	}
	found, err := a.Chats(ctx, query)
	if err != nil {
		return Chat{}, err
	}
	var named []Chat
	for _, c := range found {
		if c.JID == query {
			return c, nil
		}
		if strings.EqualFold(c.Name, query) {
			named = append(named, c)
		}
	}
	if len(named) > 0 {
		found = named
	}
	switch len(found) {
	case 0:
		return Chat{}, fmt.Errorf("%w %q", ErrNoChat, query)
	case 1:
		return found[0], nil
	}
	return Chat{}, &AmbiguousError{Query: query, Chats: found}
}

const columns = `select id, chat, sender, push_name, ts, from_me, text, raw from messages `

// Latest returns the last limit messages of a chat, oldest first.
func (a *Archive) Latest(ctx context.Context, chat string, limit int) ([]Message, error) {
	return a.oldestFirst(ctx, columns+`where chat = ? order by ts desc, rowid desc limit ?`, chat, limit)
}

// Search returns the last limit messages that contain text, oldest first. An
// empty chat means all chats. Case is ignored for the letters a to z.
func (a *Archive) Search(ctx context.Context, text, chat string, limit int) ([]Message, error) {
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text) + "%"
	return a.oldestFirst(ctx, columns+
		`where text like ? escape '\' and (? = '' or chat = ?) order by ts desc, rowid desc limit ?`,
		pattern, chat, chat, limit)
}

// WithMedia returns the last limit messages of a chat that have media, newest
// first.
func (a *Archive) WithMedia(ctx context.Context, chat string, limit int) ([]Message, error) {
	return a.query(ctx, columns+
		`where chat = ? and raw is not null order by ts desc, rowid desc limit ?`, chat, limit)
}

func (a *Archive) oldestFirst(ctx context.Context, q string, args ...any) ([]Message, error) {
	m, err := a.query(ctx, q, args...)
	for i, j := 0, len(m)-1; i < j; i, j = i+1, j-1 {
		m[i], m[j] = m[j], m[i]
	}
	return m, err
}

func (a *Archive) query(ctx context.Context, q string, args ...any) ([]Message, error) {
	rows, err := a.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("read messages: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Message{}
	for rows.Next() {
		var m Message
		var ts int64
		if err := rows.Scan(&m.ID, &m.Chat, &m.Sender, &m.PushName, &ts, &m.FromMe, &m.Text, &m.Raw); err != nil {
			return nil, fmt.Errorf("read messages: %w", err)
		}
		m.Time = time.Unix(ts, 0)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read messages: %w", err)
	}
	return out, nil
}
