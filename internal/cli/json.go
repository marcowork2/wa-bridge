package cli

import (
	"encoding/json"
	"flag"
)

func jsonFlag(fs *flag.FlagSet) *bool {
	return fs.Bool("json", false, "print JSON")
}

// printJSON writes v for a program. The text of messages is complete here, so
// control codes stay in; JSON escapes them.
func (a *App) printJSON(v any) error {
	enc := json.NewEncoder(a.Out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
