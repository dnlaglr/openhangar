package api

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/dnlaglr/openhangar/gen/go/hangar/v1"
	"github.com/dnlaglr/openhangar/gen/go/hangar/v1/hangarv1connect"
	"github.com/dnlaglr/openhangar/internal/pty"
	"github.com/dnlaglr/openhangar/internal/store"
)

const testToken = "test-token"

func newTestServer(t *testing.T) (*store.Store, hangarv1connect.EventServiceClient) {
	t.Helper()
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hangar.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	srv := httptest.NewUnstartedServer(nil)
	srv.Config.Handler = Handler(Config{
		Addr:      srv.Listener.Addr().String(),
		Token:     testToken,
		Heartbeat: time.Hour,
		Terminals: pty.NewService(),
		Store:     st,
	})
	srv.Start()
	t.Cleanup(srv.Close)

	return st, hangarv1connect.NewEventServiceClient(srv.Client(), srv.URL)
}

func write(st *store.Store, id string) error {
	return st.Write(context.Background(), func(tx *store.Tx) error {
		p := &v1.EntityUpserted{Entity: &v1.EntityUpserted_Project{Project: &v1.Project{Id: id}}}
		return tx.Upserted(v1.EntityKind_ENTITY_KIND_PROJECT, id, p)
	})
}

func mustWrite(t *testing.T, st *store.Store, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if err := write(st, id); err != nil {
			t.Fatal(err)
		}
	}
}

func subscribe(t *testing.T, c hangarv1connect.EventServiceClient, cursor int64) *connect.ServerStreamForClient[v1.SubscribeResponse] {
	t.Helper()
	req := connect.NewRequest(&v1.SubscribeRequest{Cursor: cursor})
	req.Header().Set("Authorization", "Bearer "+testToken)

	stream, err := c.Subscribe(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stream.Close() })

	return stream
}

func next(t *testing.T, stream *connect.ServerStreamForClient[v1.SubscribeResponse]) *v1.Event {
	t.Helper()
	if !stream.Receive() {
		t.Fatalf("stream ended: %v", stream.Err())
	}

	return stream.Msg().GetEvent()
}

func expectSeqs(t *testing.T, stream *connect.ServerStreamForClient[v1.SubscribeResponse], from, to int64) {
	t.Helper()
	for want := from; want <= to; want++ {
		if e := next(t, stream); e.GetSeq() != want || e.GetUpserted() == nil {
			t.Fatalf("got %v, want upsert with seq %d", e, want)
		}
	}
}

func TestSubscribeReplaysFromCursor(t *testing.T) {
	st, c := newTestServer(t)
	mustWrite(t, st, "a", "b", "c")

	stream := subscribe(t, c, 1)
	if hello := next(t, stream).GetHello(); hello == nil || hello.GetHeadSeq() != 3 {
		t.Fatalf("first event is not Hello with head_seq 3: %v", hello)
	}
	expectSeqs(t, stream, 2, 3)

	mustWrite(t, st, "d")
	expectSeqs(t, stream, 4, 4)
}

func TestSubscribeNoGapDuringReplay(t *testing.T) {
	st, c := newTestServer(t)
	for i := range 50 {
		mustWrite(t, st, strconv.Itoa(i))
	}

	errc := make(chan error, 1)
	go func() {
		for i := 50; i < 100; i++ {
			if err := write(st, strconv.Itoa(i)); err != nil {
				errc <- err
				return
			}
		}
		errc <- nil
	}()

	stream := subscribe(t, c, 0)
	if next(t, stream).GetHello() == nil {
		t.Fatal("first event is not Hello")
	}
	expectSeqs(t, stream, 1, 100)

	if err := <-errc; err != nil {
		t.Fatal(err)
	}
}

func TestSubscribeResyncWhenCursorAhead(t *testing.T) {
	st, c := newTestServer(t)
	mustWrite(t, st, "a", "b")

	stream := subscribe(t, c, 99)
	if next(t, stream).GetResync() == nil {
		t.Fatal("first event is not Resync")
	}
	if hello := next(t, stream).GetHello(); hello == nil || hello.GetHeadSeq() != 2 {
		t.Fatalf("second event is not Hello with head_seq 2: %v", hello)
	}

	expectSeqs(t, stream, 1, 2)
}
