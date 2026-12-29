package cli

import (
	"context"
	"io"
	"slices"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/marcowork2/wa-bridge/internal/archive"
)

// serveTest runs "wa mcp" and passes a connected client to check.
func serveTest(t *testing.T, link *fakeLink, args []string, check func(*mcp.ClientSession)) {
	t.Helper()
	clientSide, serverSide := mcp.NewInMemoryTransports()
	a := &App{Out: io.Discard, Err: io.Discard, Dir: fill(t), Version: "1.2.3", MCPTransport: serverSide}
	a.OpenLink = func(context.Context, *archive.Archive) (Link, func() error, error) {
		if link == nil {
			t.Error("the link was opened")
		}
		return link, func() error { return nil }, nil
	}
	done := make(chan int, 1)
	go func() { done <- a.Run(t.Context(), append([]string{"mcp"}, args...)) }()

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(cs)
	if err := cs.Close(); err != nil {
		t.Error(err)
	}
	if code := <-done; code != exitOK {
		t.Errorf("exit code %d", code)
	}
}

func tools(t *testing.T, cs *mcp.ClientSession) []string {
	t.Helper()
	list, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func TestMCPOnlyReadsByDefault(t *testing.T) {
	serveTest(t, nil, nil, func(cs *mcp.ClientSession) {
		if v := cs.InitializeResult().ServerInfo.Version; v != "1.2.3" {
			t.Errorf("version = %s", v)
		}
		if got := tools(t, cs); slices.Contains(got, "whatsapp_send") || len(got) != 3 {
			t.Errorf("tools = %v", got)
		}
	})
}

func TestMCPSendsToAllowedRecipients(t *testing.T) {
	link := &fakeLink{}
	args := []string{"-allow-send", "+31600000001", "-allow-send", "1-2@g.us"}
	serveTest(t, link, args, func(cs *mcp.ClientSession) {
		if got := tools(t, cs); !slices.Contains(got, "whatsapp_send") {
			t.Errorf("tools = %v", got)
		}
		for _, to := range []string{"31600000001@s.whatsapp.net", "31600000002@s.whatsapp.net", "1-2@g.us"} {
			if _, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "whatsapp_send", Arguments: map[string]any{"to": to, "text": "hi"}}); err != nil {
				t.Fatal(err)
			}
		}
	})
	if want := []string{"send 31600000001 hi", "send 1-2 hi"}; !slices.Equal(link.calls, want) {
		t.Errorf("calls = %q, want %q", link.calls, want)
	}
}

func TestMCPRefusesANameAsRecipient(t *testing.T) {
	if got := run(t, fill(t), &fakeLink{}, "mcp", "-allow-send", "Ada"); got.code != exitFailure {
		t.Errorf("got %+v", got)
	}
}

func TestMCPStopsQuietly(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, serverSide := mcp.NewInMemoryTransports()
	a := &App{Out: io.Discard, Err: io.Discard, Dir: t.TempDir(), MCPTransport: serverSide}
	if err := a.serve(ctx, nil, nil); err != nil {
		t.Errorf("err = %v", err)
	}
}
