package api

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	v1 "github.com/dnlaglr/openhangar/gen/go/hangar/v1"
)

func (s *server) CreateWorkspace(ctx context.Context, req *connect.Request[v1.CreateWorkspaceRequest]) (*connect.Response[v1.CreateWorkspaceResponse], error) {
	if req.Msg.GetProjectId() == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("project_id is required"))
	}

	ws, err := s.cfg.Workspaces.Create(ctx, req.Msg.GetProjectId(), req.Msg.GetName(), req.Msg.GetBaseBranch())
	if err != nil {
		return nil, domainError(err)
	}

	return connect.NewResponse(&v1.CreateWorkspaceResponse{Workspace: ws}), nil
}

func (s *server) ListWorkspaces(ctx context.Context, _ *connect.Request[v1.ListWorkspacesRequest]) (*connect.Response[v1.ListWorkspacesResponse], error) {
	workspaces, err := s.cfg.Workspaces.List(ctx)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&v1.ListWorkspacesResponse{Workspaces: workspaces}), nil
}

func (s *server) ArchiveWorkspace(ctx context.Context, req *connect.Request[v1.ArchiveWorkspaceRequest]) (*connect.Response[v1.ArchiveWorkspaceResponse], error) {
	if req.Msg.GetId() == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("id is required"))
	}

	if err := s.cfg.Workspaces.Archive(ctx, req.Msg.GetId(), req.Msg.GetForce()); err != nil {
		return nil, domainError(err)
	}

	return connect.NewResponse(&v1.ArchiveWorkspaceResponse{}), nil
}
