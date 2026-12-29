package session

import (
	"fmt"
	"io"
	"strings"

	waLog "go.mau.fi/whatsmeow/util/log"

	"github.com/marcowork2/wa-bridge/internal/safetext"
)

// logger writes the log of the library to any writer. The library's own logger
// always uses standard output, which belongs to the answers of a command and
// to the protocol of the MCP server.
type logger struct {
	out    io.Writer
	module string
	level  int
}

var levels = map[string]int{"DEBUG": 0, "INFO": 1, "WARN": 2, "ERROR": 3}

func newLogger(out io.Writer, level string) logger {
	n, ok := levels[strings.ToUpper(level)]
	if !ok {
		n = levels["ERROR"]
	}
	return logger{out: out, module: "whatsapp", level: n}
}

func (l logger) print(level, format string, args ...any) {
	if levels[level] >= l.level {
		_, _ = fmt.Fprintf(l.out, "%s %s: %s\n", level, l.module, safetext.Line(fmt.Sprintf(format, args...)))
	}
}

func (l logger) Debugf(format string, args ...any) { l.print("DEBUG", format, args...) }
func (l logger) Infof(format string, args ...any)  { l.print("INFO", format, args...) }
func (l logger) Warnf(format string, args ...any)  { l.print("WARN", format, args...) }
func (l logger) Errorf(format string, args ...any) { l.print("ERROR", format, args...) }

// Sub returns a logger for a part of the library.
func (l logger) Sub(module string) waLog.Logger {
	l.module += "/" + module
	return l
}
