package service

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/xstockstrat/config/internal/feed"
	"github.com/xstockstrat/config/internal/repository"
	"github.com/xstockstrat/config/internal/rules"
	"github.com/xstockstrat/config/internal/value"
)

func log(ctx context.Context, line rules.Line) {
	slog.LogAttrs(ctx, line.Level, line.Message, line.Attrs...)
}

func refuse(ctx context.Context, refusal *rules.Refusal) error {
	if refusal.Log != nil {
		log(ctx, *refusal.Log)
	}
	return status.Error(refusal.Code, refusal.Message)
}

func internal(err error) error { return status.Error(codes.Internal, err.Error()) }

func writeStatus(err error) error {
	if repository.CallerError(err) {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return internal(err)
}

// streamStatus gives a failed stream its status; the error of a client that left stays as it is.
func streamStatus(err error) error {
	var end *feed.EndError
	if errors.As(err, &end) || errors.Is(err, value.ErrUnserializable) {
		return internal(err)
	}
	return err
}
