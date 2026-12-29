package cli

import (
	"os"
	"strings"
	"testing"
)

// TestReadmeExamples runs the commands in the README on the demo archive, and
// compares what they print with what the README says.
func TestReadmeExamples(t *testing.T) {
	dir := t.TempDir()
	if got := run(t, dir, nil, "demo"); got.code != exitOK {
		t.Fatalf("demo: %+v", got)
	}
	data, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, session, ok := strings.Cut(string(data), "```console\n")
	if !ok {
		t.Fatal("the README has no console example")
	}
	session, _, _ = strings.Cut(session, "```")
	n := 0
	for _, example := range strings.Split(session, "$ wa ")[1:] {
		command, want, _ := strings.Cut(example, "\n")
		if command == "demo" {
			continue
		}
		n++
		if got := run(t, dir, nil, strings.Fields(command)...); got.out != strings.TrimSpace(want)+"\n" {
			t.Errorf("wa %s prints\n%s\nbut the README says\n%s", command, got.out, want)
		}
	}
	if n < 3 {
		t.Errorf("only %d examples were checked", n)
	}
}

func TestDemoKeepsRealMessages(t *testing.T) {
	dir := fill(t)
	if got := run(t, dir, nil, "demo"); got.code != exitFailure || !strings.Contains(got.err, "already has 2 chats") {
		t.Errorf("got %+v", got)
	}
	if got := run(t, dir, nil, "chats", "sailing"); got.out != "" {
		t.Errorf("invented chats were added: %s", got.out)
	}
}
