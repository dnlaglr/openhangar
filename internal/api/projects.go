package api

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	v1 "github.com/dnlaglr/openhangar/gen/go/hangar/v1"
	"github.com/dnlaglr/openhangar/internal/workspace"
)

func (s *server) AddProject(ctx context.Context, req *connect.Request[v1.AddProjectRequest]) (*connect.Response[v1.AddProjectResponse], error) {
	if req.Msg.GetPath() == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("path is required"))
	}

	p, err := s.cfg.Projects.Add(ctx, req.Msg.GetPath())
	if err != nil {
		return nil, projectError(err)
	}

	return connect.NewResponse(&v1.AddProjectResponse{Project: p}), nil
}

func (s *server) ListProjects(ctx context.Context, _ *connect.Request[v1.ListProjectsRequest]) (*connect.Response[v1.ListProjectsResponse], error) {
	projects, err := s.cfg.Projects.List(ctx)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&v1.ListProjectsResponse{Projects: projects}), nil
}

func (s *server) RemoveProject(ctx context.Context, req *connect.Request[v1.RemoveProjectRequest]) (*connect.Response[v1.RemoveProjectResponse], error) {
	if req.Msg.GetId() == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("id is required"))
	}

	if err := s.cfg.Projects.Remove(ctx, req.Msg.GetId()); err != nil {
		return nil, projectError(err)
	}

	return connect.NewResponse(&v1.RemoveProjectResponse{}), nil
}

func projectError(err error) error {
	switch {
	case errors.Is(err, workspace.ErrNotRepo):
		return connect.NewError(connect.CodeInvalidArgument, err)
	case errors.Is(err, workspace.ErrProjectExists):
		return connect.NewError(connect.CodeAlreadyExists, err)
	case errors.Is(err, workspace.ErrProjectNotFound):
		return connect.NewError(connect.CodeNotFound, err)
	default:
		return err
	}
}
