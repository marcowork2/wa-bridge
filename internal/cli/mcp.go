package cli

import (
	"context"
	"errors"
	"flag"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/marcowork2/wa-bridge/internal/archive"
	"github.com/marcowork2/wa-bridge/internal/mcpserver"
)

// serveMCP answers an assistant over standard input and output, until the
// assistant closes them.
func (a *App) serveMCP(ctx context.Context, fs *flag.FlagSet, args []string) error {
	if err := parse(fs, args); err != nil {
		return err
	}
	return a.withArchive(ctx, func(store *archive.Archive) error {
		var transport mcp.Transport = &mcp.StdioTransport{}
		if a.MCPTransport != nil {
			transport = a.MCPTransport
		}
		err := mcpserver.New(a.Version, store).Run(ctx, transport)
		if ctx.Err() == nil || !errors.Is(err, context.Canceled) {
			return err
		}
		return nil // stopped by the user
	})
}
