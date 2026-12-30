package sqlitefile

import (
	"context"
	"errors"
	"fmt"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// ErrLocked means that another program holds the lock.
var ErrLocked = errors.New("locked by another program")

// Lock takes the lock at path and returns the function that releases it. It
// does not wait. The operating system releases the lock when the program ends,
// also after a crash, so the file that stays behind means nothing.
func Lock(ctx context.Context, path string) (release func() error, err error) {
	db, err := Open(path)
	if err != nil {
		return nil, err
	}
	// A transaction belongs to one connection, and closing that connection ends
	// it. The pool must therefore not replace the connection.
	db.SetMaxOpenConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	for _, statement := range []string{"pragma busy_timeout = 0", "begin exclusive"} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return nil, errors.Join(lockError(err), db.Close())
		}
	}
	return db.Close, nil
}

func lockError(err error) error {
	var e *sqlite.Error
	if errors.As(err, &e) && e.Code()&0xff == sqlite3.SQLITE_BUSY {
		return ErrLocked
	}
	return fmt.Errorf("take the lock: %w", err)
}
