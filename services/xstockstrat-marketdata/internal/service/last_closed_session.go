package service

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	marketdatav1 "github.com/xstockstrat/contracts/gen/go/marketdata/v1"
	"github.com/xstockstrat/contracts/marketsession"
)

// GetLastClosedSession is the last NYSE regular session closed at as_of (now when unset).
func (s *MarketDataService) GetLastClosedSession(_ context.Context, req *marketdatav1.GetLastClosedSessionRequest) (*marketdatav1.GetLastClosedSessionResponse, error) {
	asOf := time.Now()
	if req.GetAsOf() != nil {
		asOf = req.GetAsOf().AsTime()
	}
	ref, live := marketsession.Reference(asOf)
	if live {
		ref = marketsession.PrevTradingDay(ref)
	}
	dayStart := marketsession.DayStart(ref)
	return &marketdatav1.GetLastClosedSessionResponse{
		SessionDate: ref.Format("2006-01-02"),
		ClosedAt:    timestamppb.New(marketsession.Close(ref)),
		DayStart:    timestamppb.New(dayStart),
		DayEnd:      timestamppb.New(dayStart.AddDate(0, 0, 1).Add(-time.Second)),
	}, nil
}
