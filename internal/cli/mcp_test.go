package cli

import (
	"context"
	"io"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPServesTheArchive(t *testing.T) {
	clientSide, serverSide := mcp.NewInMemoryTransports()
	a := &App{Out: io.Discard, Err: io.Discard, Dir: fill(t), Version: "1.2.3", MCPTransport: serverSide}
	done := make(chan int, 1)
	go func() { done <- a.Run(t.Context(), []string{"mcp"}) }()

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	if v := cs.InitializeResult().ServerInfo.Version; v != "1.2.3" {
		t.Errorf("version = %s", v)
	}
	if err := cs.Close(); err != nil {
		t.Error(err)
	}
	if code := <-done; code != exitOK {
		t.Errorf("exit code %d", code)
	}
}

func TestMCPStopsQuietly(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, serverSide := mcp.NewInMemoryTransports()
	a := &App{Out: io.Discard, Err: io.Discard, Dir: fill(t), MCPTransport: serverSide}
	if code := a.Run(ctx, []string{"mcp"}); code == exitUsage {
		t.Errorf("exit code %d", code)
	}
}
