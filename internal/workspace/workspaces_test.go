package workspace

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	v1 "github.com/dnlaglr/openhangar/gen/go/hangar/v1"
	"github.com/dnlaglr/openhangar/internal/store"
	"github.com/dnlaglr/openhangar/internal/store/db"
)

type fixture struct {
	projects   *Projects
	workspaces *Workspaces
	st         *store.Store
	project    *v1.Project
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	p, st := newProjects(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := NewWorkspaces(t.Context(), st, root)
	t.Cleanup(w.Close)

	repo := newRepo(t)
	commit := exec.CommandContext(t.Context(), "git", "-C", repo, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--allow-empty", "-m", "init")
	if out, err := commit.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}
	project, err := p.Add(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}

	return fixture{projects: p, workspaces: w, st: st, project: project}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) create(t *testing.T, name string) *v1.Workspace {
	t.Helper()
	ws, err := f.workspaces.Create(t.Context(), f.project.GetId(), name, "")
	if err != nil {
		t.Fatal(err)
	}
	f.workspaces.wg.Wait()

	row, err := f.st.Read().GetWorkspace(t.Context(), ws.GetId())
	if err != nil {
		t.Fatal(err)
	}

	return workspaceToProto(row)
}

func TestCreateCopiesConfiguredFiles(t *testing.T) {
	f := newFixture(t)
	repo := f.project.GetPath()
	writeFile(t, filepath.Join(repo, "hangar.json"), `{"copy": [".env"], "scripts": {"setup": "ignored"}}`)
	writeFile(t, filepath.Join(repo, "hangar.local.json"), `{"copy": [".env.local", "data", "missing"]}`)
	writeFile(t, filepath.Join(repo, ".env"), "committed list only")
	writeFile(t, filepath.Join(repo, ".env.local"), "local")
	writeFile(t, filepath.Join(repo, "data", "nested", "seed.sql"), "seed")

	ws := f.create(t, "Pacific Crest")
	if ws.GetStatus() != v1.WorkspaceStatus_WORKSPACE_STATUS_READY {
		t.Fatalf("status = %v (%s), want ready", ws.GetStatus(), ws.GetError())
	}
	if ws.GetSlug() != "pacific-crest" || ws.GetBranch() != "hangar/pacific-crest" {
		t.Fatalf("slug %q branch %q", ws.GetSlug(), ws.GetBranch())
	}

	for name, want := range map[string]bool{".env.local": true, "data/nested/seed.sql": true, ".env": false} {
		_, err := os.Stat(filepath.Join(ws.GetPath(), filepath.FromSlash(name)))
		if got := err == nil; got != want {
			t.Errorf("%s copied = %v, want %v", name, got, want)
		}
	}
}

func TestCreateRejectsEscapingCopyPath(t *testing.T) {
	f := newFixture(t)
	writeFile(t, filepath.Join(f.project.GetPath(), "hangar.json"), `{"copy": ["../outside"]}`)

	ws := f.create(t, "")
	if ws.GetStatus() != v1.WorkspaceStatus_WORKSPACE_STATUS_FAILED || ws.GetError() == "" {
		t.Fatalf("status = %v (%q), want failed with an error", ws.GetStatus(), ws.GetError())
	}
}

func TestCreateSuffixesTakenSlug(t *testing.T) {
	f := newFixture(t)

	first := f.create(t, "Everest")
	if err := f.workspaces.Archive(t.Context(), first.GetId(), false); err != nil {
		t.Fatal(err)
	}

	if second := f.create(t, "Everest"); second.GetSlug() != "everest-2" {
		t.Fatalf("slug = %q, want everest-2 while hangar/everest still exists", second.GetSlug())
	}
}

func TestArchiveRefusesDirtyUnlessForced(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	ws := f.create(t, "")
	writeFile(t, filepath.Join(ws.GetPath(), "notes.txt"), "uncommitted")

	if err := f.workspaces.Archive(ctx, ws.GetId(), false); !errors.Is(err, ErrWorkspaceDirty) {
		t.Fatalf("Archive(dirty) = %v, want ErrWorkspaceDirty", err)
	}
	if _, err := os.Stat(ws.GetPath()); err != nil {
		t.Fatalf("refused archive touched the worktree: %v", err)
	}

	if err := f.workspaces.Archive(ctx, ws.GetId(), true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ws.GetPath()); !os.IsNotExist(err) {
		t.Fatalf("worktree still on disk: %v", err)
	}
	if list, err := f.workspaces.List(ctx); err != nil || len(list) != 0 {
		t.Fatalf("List after archive = %v, %v; want empty", list, err)
	}

	events, err := f.st.Changes(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if last := events[len(events)-1]; last.GetRemoved().GetKind() != v1.EntityKind_ENTITY_KIND_WORKSPACE || last.GetRemoved().GetId() != ws.GetId() {
		t.Fatalf("last change = %v, want the workspace removal", last)
	}
}

func TestRecoverFailsInterruptedCreates(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id := store.NewID()
	err := f.st.Write(ctx, func(tx *store.Tx) error {
		_, err := tx.InsertWorkspace(ctx, db.InsertWorkspaceParams{
			ID:              id,
			ProjectID:       f.project.GetId(),
			Name:            "Denali",
			Slug:            "denali",
			Branch:          "hangar/denali",
			BaseBranch:      "main",
			Path:            filepath.Join(t.TempDir(), "denali"),
			Status:          int64(v1.WorkspaceStatus_WORKSPACE_STATUS_CREATING),
			OriginMachineID: f.st.MachineID(),
		})

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := f.workspaces.Recover(ctx); err != nil {
		t.Fatal(err)
	}

	row, err := f.st.Read().GetWorkspace(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != int64(v1.WorkspaceStatus_WORKSPACE_STATUS_FAILED) || !strings.Contains(row.Error, "interrupted") {
		t.Fatalf("recovered row = %+v, want failed/interrupted", row)
	}
	events, err := f.st.Changes(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if last := events[len(events)-1].GetUpserted().GetWorkspace(); last.GetStatus() != v1.WorkspaceStatus_WORKSPACE_STATUS_FAILED {
		t.Fatalf("last change = %v, want the failed upsert", last)
	}

	if err := f.workspaces.Archive(ctx, id, false); err != nil {
		t.Fatalf("Archive(failed, missing folder) = %v", err)
	}
}

func TestRemoveProjectWithWorkspaces(t *testing.T) {
	f := newFixture(t)
	ws := f.create(t, "")

	if err := f.projects.Remove(t.Context(), f.project.GetId()); !errors.Is(err, ErrProjectHasWorkspaces) {
		t.Fatalf("Remove = %v, want ErrProjectHasWorkspaces", err)
	}
	if err := f.workspaces.Archive(t.Context(), ws.GetId(), false); err != nil {
		t.Fatal(err)
	}
	if err := f.projects.Remove(t.Context(), f.project.GetId()); err != nil {
		t.Fatal(err)
	}
}
