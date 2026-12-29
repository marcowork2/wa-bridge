package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestJSON(t *testing.T) {
	dir := fill(t)
	for args, want := range map[string]struct {
		n   int
		key string
	}{
		"chats -json":        {2, "jid"},
		"chats -json zebra":  {0, ""},
		"read -json ada":     {2, "from_me"},
		"search -json hey":   {1, "sender_name"},
		"search -json zebra": {0, ""},
	} {
		got := run(t, dir, nil, strings.Fields(args)...)
		var list []map[string]any
		if err := json.Unmarshal([]byte(got.out), &list); err != nil || got.code != exitOK || list == nil || len(list) != want.n {
			t.Errorf("wa %s: %v, %+v", args, err, got)
			continue
		}
		if want.n > 0 && list[0][want.key] == nil {
			t.Errorf("wa %s: %s is missing in %v", args, want.key, list[0])
		}
		if at, ok := list0(list)["time"].(string); ok {
			if _, err := time.Parse(time.RFC3339, at); err != nil {
				t.Errorf("wa %s: %v", args, err)
			}
		}
	}
}

func TestJSONKeepsControlCodesEscaped(t *testing.T) {
	got := run(t, fill(t), nil, "read", "-json", "ada")
	if strings.Contains(got.out, "\x1b") || !strings.Contains(got.out, `\u001b[2J`) {
		t.Errorf("got %s", got.out)
	}
}

func list0(list []map[string]any) map[string]any {
	if len(list) == 0 {
		return nil
	}
	return list[0]
}
