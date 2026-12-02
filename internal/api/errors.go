package api

import (
	"errors"

	"connectrpc.com/connect"

	"github.com/dnlaglr/openhangar/internal/workspace"
)

func domainError(err error) error {
	switch {
	case errors.Is(err, workspace.ErrNotRepo),
		errors.Is(err, workspace.ErrInvalidName),
		errors.Is(err, workspace.ErrInvalidBase):
		return connect.NewError(connect.CodeInvalidArgument, err)
	case errors.Is(err, workspace.ErrProjectExists),
		errors.Is(err, workspace.ErrNoFreeSlug):
		return connect.NewError(connect.CodeAlreadyExists, err)
	case errors.Is(err, workspace.ErrProjectNotFound),
		errors.Is(err, workspace.ErrWorkspaceNotFound):
		return connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, workspace.ErrProjectHasWorkspaces),
		errors.Is(err, workspace.ErrWorkspaceBusy),
		errors.Is(err, workspace.ErrWorkspaceDirty):
		return connect.NewError(connect.CodeFailedPrecondition, err)
	default:
		return err
	}
}
