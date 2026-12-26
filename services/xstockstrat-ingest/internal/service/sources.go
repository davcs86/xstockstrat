package service

import (
	"context"
	"slices"
	"time"

	"google.golang.org/grpc/codes"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/authz"
	"github.com/xstockstrat/ingest/internal/middleware"
	"github.com/xstockstrat/ingest/internal/signals"
	"github.com/xstockstrat/ingest/internal/sources"
)

// ListSignalSources returns the caller's sources and the system's, with their health; an ADMIN may name
// one other owner instead.
func (s *Service) ListSignalSources(ctx context.Context, req *ingestv1.ListSignalSourcesRequest) (*ingestv1.ListSignalSourcesResponse, error) {
	owner, scope := authz.Owner(ctx), signals.ScopeOwnAndSystem
	foreign := authz.ForeignOwner(ctx, owner, req.GetOwnerUserId())
	selected := owner
	if foreign != "" {
		selected, scope = foreign, signals.ScopeOwn
	}
	rows, err := s.Store.Sources(ctx, selected, scope, req.GetIncludeInactive())
	if err != nil {
		return nil, err
	}
	if foreign != "" {
		slugs := make([]string, len(rows))
		for i, row := range rows {
			slugs[i] = row.Slug
		}
		if err := s.auditAdminRead(ctx, owner, foreign, "signal_source", slugs); err != nil {
			return nil, err
		}
	}
	latest, err := s.latestTemplates(ctx, rows)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := &ingestv1.ListSignalSourcesResponse{}
	for i := range rows {
		source, err := sources.Proto(&rows[i], latest)
		if err != nil {
			return nil, err
		}
		sources.WithHealth(source, &rows[i], now)
		out.Sources = append(out.Sources, source)
	}
	return out, nil
}

func (s *Service) latestTemplates(ctx context.Context, rows []sources.Row) (map[string]int32, error) {
	var ids []string
	for _, row := range rows {
		if row.OriginTemplateID != nil && *row.OriginTemplateID != "" {
			ids = append(ids, *row.OriginTemplateID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return s.Store.LatestTemplateVersions(ctx, ids)
}

// ManageSignalSource writes one of the caller's own sources; nobody, ADMIN included, writes another
// owner's.
func (s *Service) ManageSignalSource(ctx context.Context, req *ingestv1.ManageSignalSourceRequest) (*ingestv1.ManageSignalSourceResponse, error) {
	owner, slug := authz.Owner(ctx), req.GetSource().GetSlug()
	var row *sources.Row
	var err error
	switch sources.Operation(req) {
	case "register":
		row, err = s.registerSource(ctx, owner, req.GetSource(), req.GetCredentialsRef(), nil)
	case "update":
		row, err = s.updateSource(ctx, owner, req)
	case "reactivate":
		row, err = s.setSourceActive(ctx, owner, slug, true)
	case "deactivate":
		row, err = s.setSourceActive(ctx, owner, slug, false)
	default:
		return nil, middleware.Errorf(codes.InvalidArgument, "unknown operation: must be register, update, reactivate, or deactivate")
	}
	if err != nil {
		return nil, err
	}
	source, err := sources.Proto(row, nil)
	if err != nil {
		return nil, err
	}
	return &ingestv1.ManageSignalSourceResponse{Source: source}, nil
}

// registerSource is shared with InstantiateTemplate, which passes the origin to record.
func (s *Service) registerSource(ctx context.Context, owner string, src *ingestv1.SignalSource, credentialsRef string, origin *sources.Origin) (*sources.Row, error) {
	w, invalid, err := sources.Register(src, credentialsRef)
	if err != nil {
		return nil, err
	}
	return s.Store.RegisterSource(ctx, owner, w, origin, func(holders []string) error {
		if code, detail := sources.RegisterConflict(owner, w.Slug, holders); code != codes.OK {
			return middleware.Errorf(code, "%s", detail)
		}
		if invalid != "" {
			return middleware.Errorf(codes.InvalidArgument, "%s", invalid)
		}
		return nil
	})
}

func (s *Service) updateSource(ctx context.Context, owner string, req *ingestv1.ManageSignalSourceRequest) (*sources.Row, error) {
	slug := req.GetSource().GetSlug()
	stored, err := s.Store.Source(ctx, owner, slug)
	if err != nil {
		return nil, err
	}
	if stored == nil {
		return nil, s.missingSource(ctx, slug)
	}
	w, invalid, err := sources.Update(stored, req)
	if err != nil {
		return nil, err
	}
	if invalid != "" {
		return nil, middleware.Errorf(codes.InvalidArgument, "%s", invalid)
	}
	row, err := s.Store.UpdateSource(ctx, owner, w)
	if err == nil && row == nil {
		return nil, errSourceNotFound(slug)
	}
	return row, err
}

func (s *Service) setSourceActive(ctx context.Context, owner, slug string, active bool) (*sources.Row, error) {
	row, err := s.Store.SetSourceActive(ctx, owner, slug, active)
	if err == nil && row == nil {
		return nil, s.missingSource(ctx, slug)
	}
	return row, err
}

// missingSource explains a slug the caller does not hold: a system source is read-only, and any other is
// simply not found, so a foreign user's source is not revealed.
func (s *Service) missingSource(ctx context.Context, slug string) error {
	holders, err := s.Store.SlugHolders(ctx, slug)
	if err != nil {
		return err
	}
	if slices.Contains(holders, sources.SystemOwner) {
		return middleware.Errorf(codes.PermissionDenied, "system source '%s' is read-only", slug)
	}
	return errSourceNotFound(slug)
}

func errSourceNotFound(slug string) error {
	return middleware.Errorf(codes.NotFound, "source '%s' not found", slug)
}
