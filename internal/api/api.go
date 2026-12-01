package api

import (
	"context"
	"crypto/rand"
	"net/http"
	"os"
	"runtime"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/dnlaglr/openhangar/gen/go/hangar/v1"
	"github.com/dnlaglr/openhangar/gen/go/hangar/v1/hangarv1connect"
	"github.com/dnlaglr/openhangar/internal/pty"
)

type Config struct {
	Addr         string
	Token        string
	AllowOrigins []string
	Version      string
	APIVersion   int32
	Heartbeat    time.Duration
	Terminals    *pty.Service
}

type server struct {
	cfg       Config
	startedAt time.Time
}

func Handler(cfg Config) http.Handler {
	s := &server{cfg: cfg, startedAt: time.Now()}

	rpc := http.NewServeMux()
	rpc.Handle(hangarv1connect.NewEngineServiceHandler(s))
	rpc.Handle(hangarv1connect.NewEventServiceHandler(s))
	rpc.Handle(hangarv1connect.NewTerminalServiceHandler(s))

	mux := http.NewServeMux()
	mux.Handle("/", authenticate(cfg.Token, rpc))
	mux.Handle("GET /pty/{id}", cfg.Terminals)

	origins := append(defaultOrigins(), cfg.AllowOrigins...)

	return checkHost(cfg.Addr, cors(origins, mux))
}

func (s *server) GetInfo(context.Context, *connect.Request[v1.GetInfoRequest]) (*connect.Response[v1.GetInfoResponse], error) {
	return connect.NewResponse(&v1.GetInfoResponse{
		Version:    s.cfg.Version,
		ApiVersion: s.cfg.APIVersion,
		Pid:        int32(os.Getpid()), //nolint:gosec // pids fit in int32 on every supported OS
		StartedAt:  timestamppb.New(s.startedAt),
		Os:         runtime.GOOS,
		Arch:       runtime.GOARCH,
	}), nil
}

func (s *server) Subscribe(ctx context.Context, _ *connect.Request[v1.SubscribeRequest], stream *connect.ServerStream[v1.SubscribeResponse]) error {
	send := func(e *v1.Event) error {
		e.At = timestamppb.Now()

		return stream.Send(&v1.SubscribeResponse{Event: e})
	}

	if err := send(&v1.Event{Payload: &v1.Event_Hello{Hello: &v1.Hello{SubscriptionId: rand.Text()}}}); err != nil {
		return err
	}

	tick := time.NewTicker(s.cfg.Heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			if err := send(&v1.Event{Payload: &v1.Event_Heartbeat{Heartbeat: &v1.Heartbeat{}}}); err != nil {
				return err
			}
		}
	}
}

func (s *server) Open(context.Context, *connect.Request[v1.OpenRequest]) (*connect.Response[v1.OpenResponse], error) {
	id, ticket := s.cfg.Terminals.Open()

	return connect.NewResponse(&v1.OpenResponse{TerminalId: id, Ticket: ticket, Path: "/pty/" + id}), nil
}
