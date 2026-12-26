package service

import (
	"context"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/structpb"

	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/ingest/internal/backfill"
	"github.com/xstockstrat/ingest/internal/config"
	"github.com/xstockstrat/ingest/internal/middleware"
)

// auditAdminRead records an ADMIN's read of owner's objects on both users' streams. An error must fail
// the read: data is never returned unaudited. A read that found nothing emits nothing.
func (s *Service) auditAdminRead(ctx context.Context, admin, owner, kind string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	payload, err := structpb.NewStruct(map[string]any{
		"admin_id": admin, "object_kind": kind, "object_ids": backfill.AnyList(ids),
	})
	if err != nil {
		return err
	}
	streams := []string{admin, owner}
	errs := make([]error, len(streams))
	var appends sync.WaitGroup
	for i, user := range streams {
		appends.Go(func() {
			_, errs[i] = s.Ledger.AppendEvent(ctx, &ledgerv1.AppendEventRequest{
				EventType:     "audit.admin_read",
				SourceService: config.ServiceName,
				StreamKey:     "user:" + user,
				Payload:       payload,
				UserId:        user,
			})
		})
	}
	appends.Wait()
	for _, err := range errs {
		if err != nil {
			return middleware.Errorf(codes.Unavailable, "audit.admin_read append failed: %s", err)
		}
	}
	return nil
}
