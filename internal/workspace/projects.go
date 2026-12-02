package workspace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	v1 "github.com/dnlaglr/openhangar/gen/go/hangar/v1"
	"github.com/dnlaglr/openhangar/internal/git"
	"github.com/dnlaglr/openhangar/internal/store"
	"github.com/dnlaglr/openhangar/internal/store/db"
)

var (
	ErrNotRepo              = git.ErrNotRepo
	ErrProjectExists        = errors.New("repository is already a project")
	ErrProjectNotFound      = errors.New("project not found")
	ErrProjectHasWorkspaces = errors.New("project has active workspaces")
)

type Projects struct {
	st *store.Store
}

func NewProjects(st *store.Store) *Projects {
	return &Projects{st: st}
}

func (p *Projects) Add(ctx context.Context, path string) (*v1.Project, error) {
	root, err := git.TopLevel(ctx, path)
	if err != nil {
		return nil, err
	}

	now := time.Now().UnixMilli()
	var project *v1.Project
	err = p.st.Write(ctx, func(tx *store.Tx) error {
		row, err := tx.InsertProject(ctx, db.InsertProjectParams{
			ID:              store.NewID(),
			Name:            filepath.Base(root),
			Path:            root,
			OriginMachineID: p.st.MachineID(),
			CreatedAt:       now,
			UpdatedAt:       now,
		})
		if err != nil {
			return err
		}

		project = toProto(row)

		return tx.Upserted(v1.EntityKind_ENTITY_KIND_PROJECT, row.ID, upserted(project))
	})
	if isUniqueViolation(err) {
		return nil, fmt.Errorf("%w: %s", ErrProjectExists, root)
	}
	if err != nil {
		return nil, err
	}

	return project, nil
}

func (p *Projects) List(ctx context.Context) ([]*v1.Project, error) {
	rows, err := p.st.Read().ListActiveProjects(ctx)
	if err != nil {
		return nil, err
	}

	projects := make([]*v1.Project, len(rows))
	for i, r := range rows {
		projects[i] = toProto(r)
	}

	return projects, nil
}

func (p *Projects) Remove(ctx context.Context, id string) error {
	now := time.Now().UnixMilli()

	return p.st.Write(ctx, func(tx *store.Tx) error {
		active, err := tx.CountActiveWorkspaces(ctx, id)
		if err != nil {
			return err
		}
		if active > 0 {
			return fmt.Errorf("%w: %s", ErrProjectHasWorkspaces, id)
		}

		_, err = tx.SoftDeleteProject(ctx, db.SoftDeleteProjectParams{
			DeletedAt: sql.NullInt64{Int64: now, Valid: true},
			UpdatedAt: now,
			ID:        id,
		})
		if errors.Is(err, sql.ErrNoRows) {
			return alreadyRemoved(ctx, tx, id)
		}
		if err != nil {
			return err
		}

		return tx.Removed(v1.EntityKind_ENTITY_KIND_PROJECT, id)
	})
}

func alreadyRemoved(ctx context.Context, tx *store.Tx, id string) error {
	_, err := tx.GetProject(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %s", ErrProjectNotFound, id)
	}

	return err
}

func toProto(r db.Project) *v1.Project {
	return &v1.Project{
		Id:        r.ID,
		Name:      r.Name,
		Path:      r.Path,
		CreatedAt: timestamppb.New(time.UnixMilli(r.CreatedAt)),
		UpdatedAt: timestamppb.New(time.UnixMilli(r.UpdatedAt)),
	}
}

func upserted(p *v1.Project) *v1.EntityUpserted {
	return &v1.EntityUpserted{Entity: &v1.EntityUpserted_Project{Project: p}}
}

func isUniqueViolation(err error) bool {
	e, ok := errors.AsType[*sqlite.Error](err)

	return ok && e.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE
}
