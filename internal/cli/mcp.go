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
	var allowed []string
	fs.Func("allow-send", "let the assistant send to this `recipient`; repeat for more", func(s string) error {
		allowed = append(allowed, s)
		return nil
	})
	if err := parse(fs, args); err != nil {
		return err
	}
	if len(allowed) == 0 { // the keys of the link stay closed
		return a.withArchive(ctx, func(store *archive.Archive) error { return a.serve(ctx, store, nil) })
	}
	return a.withLink(ctx, func(link Link, store *archive.Archive) error {
		sending := &mcpserver.Sending{Send: link.SendText}
		for _, to := range allowed {
			jid, err := link.Recipient(to)
			if err != nil {
				return err
			}
			sending.Allowed = append(sending.Allowed, jid)
		}
		return a.serve(ctx, store, sending)
	})
}

func (a *App) serve(ctx context.Context, store *archive.Archive, sending *mcpserver.Sending) error {
	var transport mcp.Transport = &mcp.StdioTransport{}
	if a.MCPTransport != nil {
		transport = a.MCPTransport
	}
	err := mcpserver.New(a.Version, store, sending).Run(ctx, transport)
	if ctx.Err() == nil || !errors.Is(err, context.Canceled) {
		return err
	}
	return nil // stopped by the user
}
