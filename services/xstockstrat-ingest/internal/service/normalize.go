package service

import (
	"context"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/pycompat"
)

// NormalizeRawData counts the rows of a payload; a payload it cannot read is reported in the response.
func (s *Service) NormalizeRawData(_ context.Context, req *ingestv1.NormalizeRawDataRequest) (*ingestv1.NormalizeRawDataResponse, error) {
	var count func([]byte) (int, error)
	switch req.GetFormat() {
	case "csv":
		count = pycompat.CSVRows
	case "json", "alpaca_v2":
		count = pycompat.JSONRows
	default:
		return &ingestv1.NormalizeRawDataResponse{Errors: []string{"Unknown format: " + req.GetFormat()}}, nil
	}
	rows, err := count(req.GetRawData())
	if err != nil {
		return &ingestv1.NormalizeRawDataResponse{Errors: []string{err.Error()}}, nil
	}
	return &ingestv1.NormalizeRawDataResponse{RowsNormalized: int64(rows)}, nil
}
