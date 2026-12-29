// Command wa reads and sends WhatsApp messages as a linked device.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/marcowork2/wa-bridge/internal/cli"
)

var version = "dev" // set by the release build

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, errOut io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dir, err := dataDir()
	if err != nil {
		_, _ = fmt.Fprintln(errOut, "wa:", err)
		return 1
	}
	level := os.Getenv("WA_LOG")
	if level == "" {
		level = "ERROR"
	}
	app := &cli.App{Out: out, Err: errOut, Dir: dir, Version: version, LogLevel: level}
	return app.Run(ctx, args)
}

func dataDir() (string, error) {
	if dir := os.Getenv("WA_DIR"); dir != "" {
		return dir, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("no place for the data; set WA_DIR: %w", err)
	}
	return filepath.Join(base, "wa-bridge"), nil
}
