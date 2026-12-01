package shell

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/dnlaglr/openhangar/gen/go/hangar/v1"
	"github.com/dnlaglr/openhangar/gen/go/hangar/v1/hangarv1connect"
	"github.com/dnlaglr/openhangar/internal/engine"
)

const startTimeout = 10 * time.Second

type Connection struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

type Service struct {
	dataDir   string
	engineBin string
}

func NewService(dataDir, engineBin string) *Service {
	return &Service{dataDir: dataDir, engineBin: engineBin}
}

func (s *Service) EngineConnection(ctx context.Context) (Connection, error) {
	info, err := s.ensureEngine(ctx)
	if err != nil {
		return Connection{}, err
	}

	return Connection{URL: info.URL, Token: info.Token}, nil
}

func (s *Service) ensureEngine(ctx context.Context) (engine.Info, error) {
	if info, err := attach(ctx, s.dataDir); err == nil {
		return info, nil
	}

	if err := s.spawn(ctx); err != nil {
		return engine.Info{}, fmt.Errorf("start engine %s: %w", s.engineBin, err)
	}

	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()

	for {
		info, err := attach(ctx, s.dataDir)
		if err == nil {
			return info, nil
		}

		select {
		case <-ctx.Done():
			return engine.Info{}, fmt.Errorf("engine did not become healthy (see %s): %w", s.logPath(), errors.Join(err, ctx.Err()))
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func attach(ctx context.Context, dataDir string) (engine.Info, error) {
	info, err := engine.ReadInfo(dataDir)
	if err != nil {
		return info, err
	}

	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	req := connect.NewRequest(&v1.GetInfoRequest{})
	req.Header().Set("Authorization", "Bearer "+info.Token)

	_, err = hangarv1connect.NewEngineServiceClient(http.DefaultClient, info.URL).GetInfo(ctx, req)
	return info, err
}

func (s *Service) spawn(ctx context.Context) error {
	if err := os.MkdirAll(filepath.Dir(s.logPath()), 0o700); err != nil {
		return err
	}

	log, err := os.OpenFile(s.logPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = log.Close() }()

	cmd := exec.CommandContext(context.WithoutCancel(ctx), s.engineBin, "engine", "--data-dir", s.dataDir) //nolint:gosec // the binary path comes from the install dir or HANGAR_ENGINE_BIN
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = detached()
	if err := cmd.Start(); err != nil {
		return err
	}

	return cmd.Process.Release()
}

func (s *Service) logPath() string {
	return filepath.Join(s.dataDir, "logs", "engine.log")
}
