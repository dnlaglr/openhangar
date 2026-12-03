package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/dnlaglr/openhangar/internal/api"
	"github.com/dnlaglr/openhangar/internal/pty"
	"github.com/dnlaglr/openhangar/internal/store"
	"github.com/dnlaglr/openhangar/internal/workspace"
)

const APIVersion = 1

var Version = "dev"

type Config struct {
	DataDir       string
	WorkspaceRoot string
	AllowOrigins  []string
	Heartbeat     time.Duration
}

func Run(ctx context.Context, cfg Config) error {
	lock, err := acquireLock(cfg.DataDir)
	if err != nil {
		return err
	}
	defer lock.Close()

	st, err := store.Open(ctx, filepath.Join(cfg.DataDir, "hangar.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	workspaces := workspace.NewWorkspaces(ctx, st, cfg.WorkspaceRoot)
	defer workspaces.Close()
	if err := workspaces.Recover(ctx); err != nil {
		return err
	}

	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}

	addr := ln.Addr().String()
	token := newToken()
	srv := &http.Server{
		Handler: api.Handler(api.Config{
			Addr:         addr,
			Token:        token,
			AllowOrigins: cfg.AllowOrigins,
			Version:      Version,
			APIVersion:   APIVersion,
			Heartbeat:    cfg.Heartbeat,
			Terminals:    pty.NewService(),
			Store:        st,
			Projects:     workspace.NewProjects(st),
			Workspaces:   workspaces,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	info := Info{PID: os.Getpid(), Version: Version, APIVersion: APIVersion, URL: "http://" + addr, Token: token}
	if err := writeInfo(cfg.DataDir, info); err != nil {
		_ = ln.Close()
		return err
	}
	defer func() { _ = os.Remove(filepath.Join(cfg.DataDir, infoName)) }()

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	slog.Info("engine listening", "url", info.URL, "data_dir", cfg.DataDir)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	slog.Info("engine stopping")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}

	return nil
}

func newToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)

	return hex.EncodeToString(b)
}
