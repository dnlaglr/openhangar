package workspace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/dnlaglr/openhangar/gen/go/hangar/v1"
	"github.com/dnlaglr/openhangar/internal/git"
	"github.com/dnlaglr/openhangar/internal/store"
	"github.com/dnlaglr/openhangar/internal/store/db"
)

const (
	branchPrefix  = "hangar/"
	maxSlugSuffix = 100
)

var (
	ErrInvalidName       = errors.New("workspace name has no usable characters")
	ErrInvalidBase       = errors.New("invalid base branch")
	ErrNoFreeSlug        = errors.New("no free workspace slug")
	ErrWorkspaceNotFound = errors.New("workspace not found")
	ErrWorkspaceBusy     = errors.New("workspace is still being created")
	ErrWorkspaceDirty    = errors.New("workspace has uncommitted changes")
)

type Workspaces struct {
	st   *store.Store
	root string
	ctx  context.Context
	wg   sync.WaitGroup
}

func NewWorkspaces(ctx context.Context, st *store.Store, root string) *Workspaces {
	return &Workspaces{st: st, root: root, ctx: ctx}
}

func (w *Workspaces) Close() {
	w.wg.Wait()
}

func (w *Workspaces) Create(ctx context.Context, projectID, name, base string) (*v1.Workspace, error) {
	project, err := w.activeProject(ctx, projectID)
	if err != nil {
		return nil, err
	}

	base, err = resolveBase(ctx, project.Path, base)
	if err != nil {
		return nil, err
	}

	dir, err := w.projectDir(ctx, project)
	if err != nil {
		return nil, err
	}

	if name = strings.TrimSpace(name); name == "" {
		name = pickName(ctx, project.Path, dir)
	}

	ws, err := w.insert(ctx, project, dir, name, base)
	if err != nil {
		return nil, err
	}

	w.wg.Go(func() { w.prepare(ws, project.Path) })

	return ws, nil
}

func (w *Workspaces) List(ctx context.Context) ([]*v1.Workspace, error) {
	rows, err := w.st.Read().ListActiveWorkspaces(ctx)
	if err != nil {
		return nil, err
	}

	workspaces := make([]*v1.Workspace, len(rows))
	for i, r := range rows {
		workspaces[i] = workspaceToProto(r)
	}

	return workspaces, nil
}

func (w *Workspaces) Archive(ctx context.Context, id string, force bool) error {
	row, err := w.st.Read().GetWorkspace(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %s", ErrWorkspaceNotFound, id)
	}
	if err != nil {
		return err
	}
	if row.DeletedAt.Valid {
		return nil
	}
	if row.Status == int64(v1.WorkspaceStatus_WORKSPACE_STATUS_CREATING) {
		return ErrWorkspaceBusy
	}

	project, err := w.st.Read().GetProject(ctx, row.ProjectID)
	if err != nil {
		return err
	}
	if err := removeWorktree(ctx, project.Path, row.Path, force); err != nil {
		return err
	}

	now := time.Now().UnixMilli()

	return w.st.Write(ctx, func(tx *store.Tx) error {
		_, err := tx.SoftDeleteWorkspace(ctx, db.SoftDeleteWorkspaceParams{
			DeletedAt: sql.NullInt64{Int64: now, Valid: true},
			UpdatedAt: now,
			ID:        id,
		})
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}

		return tx.Removed(v1.EntityKind_ENTITY_KIND_WORKSPACE, id)
	})
}

func (w *Workspaces) Recover(ctx context.Context) error {
	return w.st.Write(ctx, func(tx *store.Tx) error {
		rows, err := tx.ReplaceWorkspaceStatus(ctx, db.ReplaceWorkspaceStatusParams{
			NewStatus: int64(v1.WorkspaceStatus_WORKSPACE_STATUS_FAILED),
			Error:     "interrupted",
			UpdatedAt: time.Now().UnixMilli(),
			OldStatus: int64(v1.WorkspaceStatus_WORKSPACE_STATUS_CREATING),
		})
		if err != nil {
			return err
		}

		for _, r := range rows {
			if err := recordWorkspace(tx, r); err != nil {
				return err
			}
		}

		return nil
	})
}

func (w *Workspaces) activeProject(ctx context.Context, id string) (db.Project, error) {
	p, err := w.st.Read().GetProject(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && p.DeletedAt.Valid) {
		return p, fmt.Errorf("%w: %s", ErrProjectNotFound, id)
	}

	return p, err
}

func (w *Workspaces) projectDir(ctx context.Context, p db.Project) (string, error) {
	older, err := w.st.Read().CountOlderActiveProjectsNamed(ctx, db.CountOlderActiveProjectsNamedParams{Name: p.Name, ID: p.ID})
	if err != nil {
		return "", err
	}

	name := p.Name
	if older > 0 {
		name += "-" + p.ID[len(p.ID)-8:]
	}

	return filepath.Join(w.root, name), nil
}

func (w *Workspaces) insert(ctx context.Context, project db.Project, dir, name, base string) (*v1.Workspace, error) {
	slug := slugify(name)
	if slug == "" {
		return nil, ErrInvalidName
	}

	for i := 1; i <= maxSlugSuffix; i++ {
		candidate := slug
		if i > 1 {
			candidate = fmt.Sprintf("%s-%d", slug, i)
		}
		if slugTaken(ctx, project.Path, dir, candidate) {
			continue
		}

		ws, err := w.insertRow(ctx, project.ID, name, candidate, filepath.Join(dir, candidate), base)
		if isUniqueViolation(err) {
			continue
		}

		return ws, err
	}

	return nil, fmt.Errorf("%w: %s", ErrNoFreeSlug, slug)
}

func (w *Workspaces) insertRow(ctx context.Context, projectID, name, slug, path, base string) (*v1.Workspace, error) {
	now := time.Now().UnixMilli()
	var ws *v1.Workspace
	err := w.st.Write(ctx, func(tx *store.Tx) error {
		row, err := tx.InsertWorkspace(ctx, db.InsertWorkspaceParams{
			ID:              store.NewID(),
			ProjectID:       projectID,
			Name:            name,
			Slug:            slug,
			Branch:          branchPrefix + slug,
			BaseBranch:      base,
			Path:            path,
			Status:          int64(v1.WorkspaceStatus_WORKSPACE_STATUS_CREATING),
			OriginMachineID: w.st.MachineID(),
			CreatedAt:       now,
			UpdatedAt:       now,
		})
		if err != nil {
			return err
		}

		ws = workspaceToProto(row)

		return recordWorkspace(tx, row)
	})

	return ws, err
}

func (w *Workspaces) prepare(ws *v1.Workspace, repo string) {
	status, msg := v1.WorkspaceStatus_WORKSPACE_STATUS_READY, ""
	if err := setup(w.ctx, ws, repo); err != nil {
		status, msg = v1.WorkspaceStatus_WORKSPACE_STATUS_FAILED, err.Error()
	}

	if err := w.setStatus(context.WithoutCancel(w.ctx), ws.GetId(), status, msg); err != nil {
		slog.Error("workspace status update failed", "workspace", ws.GetId(), "err", err)
	}
}

func (w *Workspaces) setStatus(ctx context.Context, id string, status v1.WorkspaceStatus, msg string) error {
	return w.st.Write(ctx, func(tx *store.Tx) error {
		row, err := tx.SetWorkspaceStatus(ctx, db.SetWorkspaceStatusParams{
			Status:    int64(status),
			Error:     msg,
			UpdatedAt: time.Now().UnixMilli(),
			ID:        id,
		})
		if err != nil {
			return err
		}

		return recordWorkspace(tx, row)
	})
}

func setup(ctx context.Context, ws *v1.Workspace, repo string) error {
	// TODO: fetch the base branch first once credential prompts are handled
	if err := git.AddWorktree(ctx, repo, ws.GetPath(), ws.GetBranch(), ws.GetBaseBranch()); err != nil {
		return err
	}

	cfg, err := loadConfig(repo)
	if err != nil {
		return err
	}

	return copyFiles(repo, ws.GetPath(), cfg.Copy)
}

func resolveBase(ctx context.Context, repo, base string) (string, error) {
	if base == "" {
		var err error
		if base, err = git.DefaultBranch(ctx, repo); err != nil {
			return "", fmt.Errorf("%w: %w", ErrInvalidBase, err)
		}
	}
	if err := git.VerifyCommit(ctx, repo, base); err != nil {
		return "", fmt.Errorf("%w: %s has no commit", ErrInvalidBase, base)
	}

	return base, nil
}

func pickName(ctx context.Context, repo, dir string) string {
	order := rand.Perm(len(trailNames)) //nolint:gosec // names need no cryptographic randomness
	for _, i := range order {
		if !slugTaken(ctx, repo, dir, slugify(trailNames[i])) {
			return trailNames[i]
		}
	}

	return trailNames[order[0]]
}

func slugTaken(ctx context.Context, repo, dir, slug string) bool {
	if _, err := os.Stat(filepath.Join(dir, slug)); !errors.Is(err, fs.ErrNotExist) {
		return true
	}
	exists, err := git.BranchExists(ctx, repo, branchPrefix+slug)

	return exists || err != nil
}

func removeWorktree(ctx context.Context, repo, path string, force bool) error {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return git.PruneWorktrees(ctx, repo)
	}

	if !force {
		dirty, err := git.IsDirty(ctx, path)
		if err != nil {
			return err
		}
		if dirty {
			return ErrWorkspaceDirty
		}
	}

	return git.RemoveWorktree(ctx, repo, path)
}

func recordWorkspace(tx *store.Tx, r db.Workspace) error {
	return tx.Upserted(v1.EntityKind_ENTITY_KIND_WORKSPACE, r.ID, &v1.EntityUpserted{
		Entity: &v1.EntityUpserted_Workspace{Workspace: workspaceToProto(r)},
	})
}

func workspaceToProto(r db.Workspace) *v1.Workspace {
	return &v1.Workspace{
		Id:         r.ID,
		ProjectId:  r.ProjectID,
		Name:       r.Name,
		Slug:       r.Slug,
		Branch:     r.Branch,
		BaseBranch: r.BaseBranch,
		Path:       r.Path,
		Status:     v1.WorkspaceStatus(r.Status), //nolint:gosec // status is only ever written from a WorkspaceStatus value
		Error:      r.Error,
		CreatedAt:  timestamppb.New(time.UnixMilli(r.CreatedAt)),
		UpdatedAt:  timestamppb.New(time.UnixMilli(r.UpdatedAt)),
	}
}
