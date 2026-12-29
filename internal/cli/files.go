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
)

// maxFile is the largest file to send. The whole file is encrypted in memory.
const maxFile = 100 << 20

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
