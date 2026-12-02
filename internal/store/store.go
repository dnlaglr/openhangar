package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	// Registers the "sqlite" database/sql driver.
	_ "modernc.org/sqlite"

	v1 "github.com/dnlaglr/openhangar/gen/go/hangar/v1"
	"github.com/dnlaglr/openhangar/internal/store/db"
)

const (
	opUpsert = 1
	opRemove = 2
)

type Store struct {
	writer    *sql.DB
	reader    *sql.DB
	q         *db.Queries
	read      *db.Queries
	machineID string
	writeMu   sync.Mutex
	bus       bus
}

type Tx struct {
	*db.Queries
	ctx    context.Context
	events []*v1.Event
}

func Open(ctx context.Context, path string) (*Store, error) {
	writer, err := openDB(path)
	if err != nil {
		return nil, err
	}
	writer.SetMaxOpenConns(1)

	reader, err := openDB(path, "query_only(1)")
	if err != nil {
		_ = writer.Close()
		return nil, err
	}

	s := &Store{writer: writer, reader: reader, q: db.New(writer), read: db.New(reader)}
	if err := s.init(ctx); err != nil {
		_ = s.Close()
		return nil, err
	}

	return s, nil
}

func openDB(path string, extra ...string) (*sql.DB, error) {
	q := url.Values{}
	for _, p := range append([]string{"auto_vacuum(INCREMENTAL)", "journal_mode(WAL)", "synchronous(NORMAL)", "foreign_keys(1)", "busy_timeout(5000)"}, extra...) {
		q.Add("_pragma", p)
	}

	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}

	u := url.URL{Scheme: "file", Path: p, RawQuery: q.Encode()}

	return sql.Open("sqlite", u.String())
}

func (s *Store) init(ctx context.Context) error {
	if err := migrate(ctx, s.writer); err != nil {
		return err
	}

	id, err := s.q.GetMachineID(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		id = NewID()
		err = s.q.InsertMachine(ctx, db.InsertMachineParams{ID: id, CreatedAt: time.Now().UnixMilli()})
	}
	if err != nil {
		return err
	}

	s.machineID = id

	if err := s.compact(ctx); err != nil {
		return err
	}
	_, err = s.writer.ExecContext(ctx, "PRAGMA incremental_vacuum")

	return err
}

func (s *Store) Close() error {
	return errors.Join(s.reader.Close(), s.writer.Close())
}

func (s *Store) Read() *db.Queries {
	return s.read
}

func (s *Store) MachineID() string {
	return s.machineID
}

func NewID() string {
	return uuid.Must(uuid.NewV7()).String()
}

func (s *Store) Write(ctx context.Context, fn func(*Tx) error) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	sqlTx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = sqlTx.Rollback() }()

	tx := &Tx{Queries: s.q.WithTx(sqlTx), ctx: ctx}
	if err := fn(tx); err != nil {
		return err
	}

	if err := sqlTx.Commit(); err != nil {
		return err
	}

	s.bus.publish(tx.events)

	return nil
}

func (t *Tx) Upserted(kind v1.EntityKind, id string, e *v1.EntityUpserted) error {
	payload, err := proto.Marshal(e)
	if err != nil {
		return err
	}

	return t.record(kind, id, opUpsert, payload)
}

func (t *Tx) Removed(kind v1.EntityKind, id string) error {
	return t.record(kind, id, opRemove, nil)
}

func (t *Tx) record(kind v1.EntityKind, id string, op int64, payload []byte) error {
	row, err := t.InsertChange(t.ctx, db.InsertChangeParams{
		Kind:     int64(kind),
		EntityID: id,
		Op:       op,
		Payload:  payload,
		At:       time.Now().UnixMilli(),
	})
	if err != nil {
		return err
	}

	ev, err := toEvent(row)
	if err != nil {
		return err
	}
	t.events = append(t.events, ev)

	return nil
}

func (s *Store) Changes(ctx context.Context, after int64) ([]*v1.Event, error) {
	rows, err := s.read.ListChangesAfter(ctx, after)
	if err != nil {
		return nil, err
	}

	events := make([]*v1.Event, 0, len(rows))
	for _, r := range rows {
		ev, err := toEvent(r)
		if err != nil {
			return nil, err
		}

		events = append(events, ev)
	}

	return events, nil
}

func (s *Store) HeadSeq(ctx context.Context) (int64, error) {
	seq, err := s.read.HeadSeq(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}

	return seq, err
}

func (s *Store) compact(ctx context.Context) error {
	return s.q.CompactChanges(ctx)
}

func toEvent(c db.Change) (*v1.Event, error) {
	ev := &v1.Event{Seq: c.Seq, At: timestamppb.New(time.UnixMilli(c.At))}

	switch c.Op {
	case opUpsert:
		var u v1.EntityUpserted
		if err := proto.Unmarshal(c.Payload, &u); err != nil {
			return nil, fmt.Errorf("change %d: %w", c.Seq, err)
		}

		ev.Payload = &v1.Event_Upserted{Upserted: &u}
	case opRemove:
		kind := v1.EntityKind(c.Kind) //nolint:gosec // kind is only ever written from an EntityKind value
		ev.Payload = &v1.Event_Removed{Removed: &v1.EntityRemoved{Kind: kind, Id: c.EntityID}}
	default:
		return nil, fmt.Errorf("change %d: unknown op %d", c.Seq, c.Op)
	}

	return ev, nil
}
