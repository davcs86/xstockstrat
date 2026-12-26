package service

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/authz"
	"github.com/xstockstrat/ingest/internal/middleware"
	"github.com/xstockstrat/ingest/internal/sources"
	"github.com/xstockstrat/ingest/internal/telemetry"
)

// ListTemplates returns every template that is not retired.
func (s *Service) ListTemplates(ctx context.Context, _ *ingestv1.ListTemplatesRequest) (*ingestv1.ListTemplatesResponse, error) {
	rows, err := s.Store.ActiveTemplates(ctx)
	if err != nil {
		return nil, err
	}
	out := &ingestv1.ListTemplatesResponse{}
	for i := range rows {
		template, err := sources.TemplateProto(&rows[i])
		if err != nil {
			return nil, err
		}
		out.Templates = append(out.Templates, template)
	}
	return out, nil
}

// ManageTemplate writes the shared catalog. Templates the system created are read-only for ADMINs too.
func (s *Service) ManageTemplate(ctx context.Context, req *ingestv1.ManageTemplateRequest) (*ingestv1.SourceTemplate, error) {
	if !authz.IsAdmin(ctx) {
		return nil, errAdminOnly()
	}
	meta := req.GetTemplate().GetMeta()
	id := meta.GetTemplateId()
	var row *sources.TemplateRow
	var err error
	switch req.GetOperation() {
	case commonv1.TemplateOperation_TEMPLATE_OPERATION_CREATE:
		if id == "" {
			return nil, middleware.Errorf(codes.InvalidArgument, "template_id required")
		}
		var payload string
		if payload, err = templatePayload(req); err != nil {
			return nil, err
		}
		row, err = s.Store.CreateTemplate(ctx, id, meta.GetName(), meta.GetDescription(), payload, authz.Owner(ctx))
		if err == nil && row == nil {
			return nil, middleware.Errorf(codes.AlreadyExists, "template '%s' already exists", id)
		}
	case commonv1.TemplateOperation_TEMPLATE_OPERATION_UPDATE:
		if err = s.refuseSystemTemplate(ctx, id); err != nil {
			return nil, err
		}
		var payload string
		if payload, err = templatePayload(req); err != nil {
			return nil, err
		}
		row, err = s.Store.UpdateTemplate(ctx, id, meta.GetName(), meta.GetDescription(), payload)
	case commonv1.TemplateOperation_TEMPLATE_OPERATION_RETIRE:
		if err = s.refuseSystemTemplate(ctx, id); err != nil {
			return nil, err
		}
		row, err = s.Store.RetireTemplate(ctx, id)
	default:
		return nil, middleware.Errorf(codes.InvalidArgument, "unknown operation: must be create, update, or retire")
	}
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errTemplateNotFound(id)
	}
	return sources.TemplateProto(row)
}

func templatePayload(req *ingestv1.ManageTemplateRequest) (string, error) {
	payload, invalid, err := sources.TemplatePayload(req.GetTemplate().GetPayload())
	if invalid != "" {
		return "", middleware.Errorf(codes.InvalidArgument, "%s", invalid)
	}
	return payload, err
}

func (s *Service) refuseSystemTemplate(ctx context.Context, id string) error {
	row, err := s.Store.Template(ctx, id)
	if err == nil && row != nil && row.CreatedBy == sources.SystemOwner {
		return middleware.Errorf(codes.PermissionDenied, "system template '%s' is read-only", id)
	}
	return err
}

func errTemplateNotFound(id string) error {
	return middleware.Errorf(codes.NotFound, "template '%s' not found", id)
}

// InstantiateTemplate copies a template into a source the caller owns. Only a success or a refusal is
// counted: an unhandled error has no outcome.
func (s *Service) InstantiateTemplate(ctx context.Context, req *ingestv1.InstantiateTemplateRequest) (*ingestv1.SignalSource, error) {
	source, err := s.instantiate(ctx, req)
	var refusal *middleware.Error
	switch {
	case err == nil:
		telemetry.RecordTemplateInstantiate(ctx, codes.OK)
	case errors.As(err, &refusal):
		telemetry.RecordTemplateInstantiate(ctx, refusal.Code)
	}
	return source, err
}

func (s *Service) instantiate(ctx context.Context, req *ingestv1.InstantiateTemplateRequest) (*ingestv1.SignalSource, error) {
	row, err := s.Store.Template(ctx, req.GetTemplateId())
	if err != nil {
		return nil, err
	}
	if row == nil || row.RetiredAt != nil {
		return nil, errTemplateNotFound(req.GetTemplateId())
	}
	template, err := sources.TemplateProto(row)
	if err != nil {
		return nil, err
	}
	src := template.GetPayload()
	if req.GetSlug() != "" {
		src.Slug = req.GetSlug()
	}
	if src.GetSlug() == "" {
		return nil, middleware.Errorf(codes.InvalidArgument, "slug is required")
	}
	origin := &sources.Origin{TemplateID: row.TemplateID, Version: row.Version}
	created, err := s.registerSource(ctx, authz.Owner(ctx), src, req.GetCredentialsRef(), origin)
	if err != nil {
		return nil, err
	}
	return sources.Proto(created, map[string]int32{row.TemplateID: row.Version})
}
