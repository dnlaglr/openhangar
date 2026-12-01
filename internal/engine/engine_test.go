package engine

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/dnlaglr/openhangar/gen/go/hangar/v1"
	"github.com/dnlaglr/openhangar/gen/go/hangar/v1/hangarv1connect"
)

func TestRun(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- Run(ctx, Config{DataDir: dir, Heartbeat: time.Hour}) }()

	info := waitForInfo(t, dir)
	if info.PID != os.Getpid() || info.Token == "" {
		t.Fatalf("unexpected engine.json: %+v", info)
	}
	if _, err := acquireLock(dir); err == nil {
		t.Fatal("second lock succeeded while the engine is running")
	}

	got, err := hangarv1connect.NewEngineServiceClient(http.DefaultClient, info.URL).GetInfo(ctx, withToken(info.Token, &v1.GetInfoRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Msg.GetPid() != int32(os.Getpid()) || got.Msg.GetApiVersion() != APIVersion { //nolint:gosec // test pid fits
		t.Fatalf("unexpected info: %v", got.Msg)
	}

	stream, err := hangarv1connect.NewEventServiceClient(http.DefaultClient, info.URL).Subscribe(ctx, withToken(info.Token, &v1.SubscribeRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if !stream.Receive() || stream.Msg().GetEvent().GetHello().GetSubscriptionId() == "" {
		t.Fatalf("first event is not Hello: %v %v", stream.Msg(), stream.Err())
	}
	_ = stream.Close()

	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, infoName)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("engine.json still present after shutdown: %v", err)
	}
	lock, err := acquireLock(dir)
	if err != nil {
		t.Fatalf("lock not released after shutdown: %v", err)
	}

	_ = lock.Close()
}

func waitForInfo(t *testing.T, dir string) Info {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		info, err := ReadInfo(dir)
		if err == nil {
			return info
		}
		if time.Now().After(deadline) {
			t.Fatalf("engine.json never appeared: %v", err)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

func withToken[T any](token string, msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	req.Header().Set("Authorization", "Bearer "+token)

	return req
}
