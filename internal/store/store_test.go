package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"testing"

	v1 "github.com/dnlaglr/openhangar/gen/go/hangar/v1"
)

func openTemp(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hangar.db")
	s, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	return s, path
}

func project(id, name string) *v1.EntityUpserted {
	return &v1.EntityUpserted{Entity: &v1.EntityUpserted_Project{Project: &v1.Project{Id: id, Name: name}}}
}

func upsert(t *testing.T, s *Store, id, name string) {
	t.Helper()
	err := s.Write(t.Context(), func(tx *Tx) error {
		return tx.Upserted(v1.EntityKind_ENTITY_KIND_PROJECT, id, project(id, name))
	})
	if err != nil {
		t.Fatal(err)
	}
}

func pragma(t *testing.T, s *Store, name string) string {
	t.Helper()
	var v string
	if err := s.writer.QueryRowContext(t.Context(), "PRAGMA "+name).Scan(&v); err != nil {
		t.Fatal(err)
	}

	return v
}

func headSeq(t *testing.T, s *Store) int64 {
	t.Helper()
	head, err := s.HeadSeq(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return head
}

func TestOpenMigratesEmpty(t *testing.T) {
	s, path := openTemp(t)

	if got, want := pragma(t, s, "user_version"), strconv.Itoa(latestVersion()); got != want {
		t.Fatalf("user_version = %s, want %s", got, want)
	}
	if got := pragma(t, s, "auto_vacuum"); got != "2" {
		t.Fatalf("auto_vacuum = %s, want 2", got)
	}
	if got := pragma(t, s, "journal_mode"); got != "wal" {
		t.Fatalf("journal_mode = %s, want wal", got)
	}

	id := s.MachineID()
	if id == "" {
		t.Fatal("empty machine id")
	}
	_ = s.Close()

	s2, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()

	if s2.MachineID() != id {
		t.Fatalf("machine id changed: %s -> %s", id, s2.MachineID())
	}
}

func TestOpenRefusesNewerVersion(t *testing.T) {
	s, path := openTemp(t)
	if _, err := s.writer.ExecContext(t.Context(), fmt.Sprintf("PRAGMA user_version = %d", latestVersion()+1)); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()

	if s2, err := Open(t.Context(), path); err == nil {
		_ = s2.Close()
		t.Fatal("opened a database newer than this engine")
	}
}

func TestWriteCommitsChangeWithState(t *testing.T) {
	s, _ := openTemp(t)
	ctx := t.Context()

	upsert(t, s, "a", "x")
	events, err := s.Changes(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].GetSeq() != 1 || events[0].GetUpserted().GetProject().GetId() != "a" || events[0].GetAt() == nil {
		t.Fatalf("unexpected changes: %v", events)
	}

	boom := errors.New("boom")
	err = s.Write(ctx, func(tx *Tx) error {
		if err := tx.Upserted(v1.EntityKind_ENTITY_KIND_PROJECT, "b", project("b", "y")); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("Write error = %v, want boom", err)
	}
	if head := headSeq(t, s); head != 1 {
		t.Fatalf("head seq after rollback = %d, want 1", head)
	}
}

func TestCompactKeepsLatestPerEntity(t *testing.T) {
	s, _ := openTemp(t)
	ctx := t.Context()

	upsert(t, s, "a", "v1")
	old := headSeq(t, s)
	upsert(t, s, "a", "v2")
	upsert(t, s, "b", "v1")
	if err := s.Write(ctx, func(tx *Tx) error { return tx.Removed(v1.EntityKind_ENTITY_KIND_PROJECT, "b") }); err != nil {
		t.Fatal(err)
	}

	if err := s.compact(ctx); err != nil {
		t.Fatal(err)
	}

	for _, cursor := range []int64{0, old} {
		events, err := s.Changes(ctx, cursor)
		if err != nil {
			t.Fatal(err)
		}
		if len(events) != 2 ||
			events[0].GetUpserted().GetProject().GetName() != "v2" ||
			events[1].GetRemoved().GetId() != "b" {
			t.Fatalf("cursor %d: unexpected changes after compaction: %v", cursor, events)
		}
	}
}
