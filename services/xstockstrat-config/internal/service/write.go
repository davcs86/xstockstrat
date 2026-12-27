package service

import (
	"context"
	"log/slog"
	"strconv"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/authz"
	"github.com/xstockstrat/config/internal/rules"
	"github.com/xstockstrat/config/internal/secret"
)

// SetConfig stores a value and announces it. The two statements are not one transaction: when the
// announcement fails the row stays, the caller gets the error, and the backstop reload picks it up.
func (s *Server) SetConfig(ctx context.Context, req *configv1.SetConfigRequest) (*configv1.SetConfigResponse, error) {
	d := rules.NewDecision(req, authz.FromContext(ctx))
	if refusal := d.Admit(); refusal != nil {
		return nil, refuse(ctx, refusal)
	}
	if siblings := d.Siblings(); len(siblings) > 0 {
		stored, err := s.repo.Siblings(ctx, d.Environment, siblings)
		if err != nil {
			return nil, s.readFailed(ctx, "setConfig cross-key sibling read failed", d, err)
		}
		skipped, refusal := d.Order(stored)
		for _, line := range skipped {
			log(ctx, line)
		}
		if refusal != nil {
			return nil, refuse(ctx, refusal)
		}
	}

	exact, err := s.repo.StoredKey(ctx, d.Namespace, d.Key, d.Environment, d.UserID)
	var global *rules.StoredKey
	if err == nil && d.UserID != "" {
		global, err = s.repo.StoredKey(ctx, d.Namespace, d.Key, d.Environment, "")
	}
	if err != nil {
		return nil, s.readFailed(ctx, "setConfig existence gate failed", d, err)
	}
	if refusal := d.Resolve(exact, global); refusal != nil {
		return nil, refuse(ctx, refusal)
	}

	var blob []byte
	if d.Secret {
		if blob, err = encrypt(d.Text); err != nil {
			return nil, status.Error(codes.Internal, "secret encryption failed: "+err.Error())
		}
	}
	if err := s.repo.Upsert(ctx, d, blob); err != nil {
		return nil, writeStatus(err)
	}
	if err := s.repo.Announce(ctx, d.ChangePayload()); err != nil {
		return nil, writeStatus(err)
	}
	now := s.now()
	return &configv1.SetConfigResponse{Version: strconv.FormatInt(now.UnixMilli(), 10), UpdatedAt: rules.Timestamp(now)}, nil
}

func (s *Server) readFailed(ctx context.Context, message string, d *rules.Decision, err error) error {
	slog.ErrorContext(ctx, message, "namespace", d.Namespace, "key", d.Key, "env", d.Environment, "error", err.Error())
	return internal(err)
}

func encrypt(plaintext string) ([]byte, error) {
	key, err := secret.LoadKey()
	if err != nil {
		return nil, err
	}
	return secret.Encrypt(key, plaintext)
}
