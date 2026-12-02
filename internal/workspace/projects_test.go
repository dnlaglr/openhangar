package workspace

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/dnlaglr/openhangar/internal/store"
)

func newProjects(t *testing.T) (*Projects, *store.Store) {
	t.Helper()
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hangar.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	return NewProjects(st), st
}

func newRepo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), "git", "init", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}

	return dir
}

func headSeq(t *testing.T, st *store.Store) int64 {
	t.Helper()
	head, err := st.HeadSeq(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return head
}

func TestAddListRemove(t *testing.T) {
	p, st := newProjects(t)
	ctx := t.Context()
	repo := newRepo(t)

	got, err := p.Add(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if got.GetPath() != repo || got.GetName() != filepath.Base(repo) {
		t.Fatalf("unexpected project: %v", got)
	}
	if id, err := uuid.Parse(got.GetId()); err != nil || id.Version() != 7 {
		t.Fatalf("id %q is not a UUIDv7: %v", got.GetId(), err)
	}

	list, err := p.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].GetId() != got.GetId() {
		t.Fatalf("List = %v, want the added project", list)
	}

	if err := p.Remove(ctx, got.GetId()); err != nil {
		t.Fatal(err)
	}
	if list, err = p.List(ctx); err != nil || len(list) != 0 {
		t.Fatalf("List after remove = %v, %v; want empty", list, err)
	}

	events, err := st.Changes(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 ||
		events[0].GetUpserted().GetProject().GetId() != got.GetId() ||
		events[1].GetRemoved().GetId() != got.GetId() {
		t.Fatalf("changes = %v, want upsert then removal", events)
	}
}

func TestAddRejectsNonRepo(t *testing.T) {
	p, st := newProjects(t)

	for _, path := range []string{t.TempDir(), filepath.Join(t.TempDir(), "missing")} {
		if _, err := p.Add(t.Context(), path); !errors.Is(err, ErrNotRepo) {
			t.Fatalf("Add(%q) = %v, want ErrNotRepo", path, err)
		}
	}
	if head := headSeq(t, st); head != 0 {
		t.Fatalf("head seq = %d, want 0", head)
	}
}

func TestAddSubdirIsDuplicate(t *testing.T) {
	p, _ := newProjects(t)
	ctx := t.Context()
	repo := newRepo(t)
	if _, err := p.Add(ctx, repo); err != nil {
		t.Fatal(err)
	}

	sub := filepath.Join(repo, "sub")
	if err := os.Mkdir(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	dupes := []string{sub + string(filepath.Separator)}
	if runtime.GOOS == "windows" {
		dupes = append(dupes, strings.ToUpper(repo))
	}

	for _, path := range dupes {
		if _, err := p.Add(ctx, path); !errors.Is(err, ErrProjectExists) {
			t.Fatalf("Add(%q) = %v, want ErrProjectExists", path, err)
		}
	}
}

func TestReAddAfterRemoveIsFresh(t *testing.T) {
	p, _ := newProjects(t)
	ctx := t.Context()
	repo := newRepo(t)

	first, err := p.Add(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Remove(ctx, first.GetId()); err != nil {
		t.Fatal(err)
	}

	second, err := p.Add(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if second.GetId() == first.GetId() {
		t.Fatal("re-added project reused the removed project's id")
	}
}

func TestRemoveIdempotent(t *testing.T) {
	p, st := newProjects(t)
	ctx := t.Context()

	got, err := p.Add(ctx, newRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Remove(ctx, got.GetId()); err != nil {
		t.Fatal(err)
	}
	head := headSeq(t, st)

	if err := p.Remove(ctx, got.GetId()); err != nil {
		t.Fatalf("second Remove = %v, want nil", err)
	}
	if after := headSeq(t, st); after != head {
		t.Fatalf("second Remove wrote a change: head %d -> %d", head, after)
	}
	if err := p.Remove(ctx, store.NewID()); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("Remove(unknown) = %v, want ErrProjectNotFound", err)
	}
}

func TestConcurrentAddSamePath(t *testing.T) {
	p, st := newProjects(t)
	repo := newRepo(t)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() { _, errs[i] = p.Add(t.Context(), repo) })
	}
	wg.Wait()

	ok, exists := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrProjectExists):
			exists++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || exists != 1 {
		t.Fatalf("got %d successes and %d ErrProjectExists, want 1 and 1", ok, exists)
	}
	if head := headSeq(t, st); head != 1 {
		t.Fatalf("head seq = %d, want 1", head)
	}
}
