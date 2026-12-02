package api

import (
	"context"
	"crypto/rand"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/dnlaglr/openhangar/gen/go/hangar/v1"
)

func (s *server) Subscribe(ctx context.Context, req *connect.Request[v1.SubscribeRequest], stream *connect.ServerStream[v1.SubscribeResponse]) error {
	send := func(e *v1.Event) error {
		return stream.Send(&v1.SubscribeResponse{Event: e})
	}

	st := s.cfg.Store
	sub := st.Subscribe()
	defer func() { sub.Close() }()

	head, err := st.HeadSeq(ctx)
	if err != nil {
		return err
	}

	last := req.Msg.GetCursor()
	if last > head {
		if err := send(transient(&v1.Event{Payload: &v1.Event_Resync{Resync: &v1.Resync{}}})); err != nil {
			return err
		}

		last = 0
	}

	if err := send(transient(&v1.Event{Payload: &v1.Event_Hello{Hello: &v1.Hello{SubscriptionId: rand.Text(), HeadSeq: head}}})); err != nil {
		return err
	}

	tick := time.NewTicker(s.cfg.Heartbeat)
	defer tick.Stop()

	for {
		replay, err := st.Changes(ctx, last)
		if err != nil {
			return err
		}

		for _, e := range replay {
			if err := send(e); err != nil {
				return err
			}

			last = e.GetSeq()
		}

	live:
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-tick.C:
				if err := send(transient(&v1.Event{Payload: &v1.Event_Heartbeat{Heartbeat: &v1.Heartbeat{}}})); err != nil {
					return err
				}
			case e, ok := <-sub.Events():
				if !ok {
					sub = st.Subscribe()
					break live
				}
				if e.GetSeq() <= last {
					continue
				}
				if err := send(e); err != nil {
					return err
				}

				last = e.GetSeq()
			}
		}
	}
}

func transient(e *v1.Event) *v1.Event {
	e.At = timestamppb.Now()

	return e
}
