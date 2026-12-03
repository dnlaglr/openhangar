package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dnlaglr/openhangar/internal/engine"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("hangar failed", "err", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return usage()
	}

	switch args[0] {
	case "engine":
		return runEngine(args[1:])
	case "version":
		fmt.Println(engine.Version)
		return nil
	default:
		return usage()
	}
}

func usage() error {
	return errors.New("usage: hangar <engine|version>")
}

func runEngine(args []string) error {
	dataDir, err := engine.DefaultDataDir()
	if err != nil {
		return err
	}

	workspaceRoot, err := engine.DefaultWorkspaceRoot()
	if err != nil {
		return err
	}

	cfg := engine.Config{}
	fs := flag.NewFlagSet("engine", flag.ExitOnError)
	fs.StringVar(&cfg.DataDir, "data-dir", dataDir, "directory for engine state")
	fs.StringVar(&cfg.WorkspaceRoot, "workspace-root", workspaceRoot, "directory for workspace worktrees")
	fs.Func("allow-origin", "extra allowed browser origin (repeatable)", func(s string) error {
		cfg.AllowOrigins = append(cfg.AllowOrigins, s)
		return nil
	})
	fs.DurationVar(&cfg.Heartbeat, "heartbeat", 15*time.Second, "event stream keepalive interval")
	if err := fs.Parse(args); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return engine.Run(ctx, cfg)
}
