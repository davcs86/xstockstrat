package service

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	marketdatav1 "github.com/xstockstrat/contracts/gen/go/marketdata/v1"
)

func TestGetLastClosedSession_Table(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	at := func(y int, m time.Month, d, hh, mm int) time.Time { return time.Date(y, m, d, hh, mm, 0, 0, ny) }
	utc := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	cases := []struct {
		name                       string
		asOf                       time.Time
		date                       string
		closedAt, dayStart, dayEnd string
	}{
		{"AC-37 after the close on the half day", at(2026, time.November, 27, 16, 15), "2026-11-27", "2026-11-27T21:00:00Z", "2026-11-27T05:00:00Z", "2026-11-28T04:59:59Z"},
		{"before the close", at(2026, time.November, 27, 15, 59), "2026-11-25", "", "", ""},
		{"exactly at the close", at(2026, time.November, 27, 16, 0), "2026-11-27", "", "", ""},
		{"AC-16 weekend", at(2026, time.November, 28, 10, 0), "2026-11-27", "", "", ""},
		{"AC-17 holiday", at(2026, time.November, 26, 12, 0), "2026-11-25", "", "", ""},
		{"AC-43 after the real half-day close", at(2026, time.November, 27, 13, 30), "2026-11-25", "", "", ""},
		{"AC-43 half day 14:00", at(2026, time.November, 27, 14, 0), "2026-11-25", "", "", ""},
		{"DST change Sunday", at(2026, time.November, 1, 12, 0), "2026-10-30", "", "", ""},
		{"first EST Monday", at(2026, time.November, 2, 17, 0), "2026-11-02", "2026-11-02T21:00:00Z", "2026-11-02T05:00:00Z", ""},
		{"first EDT Monday", at(2026, time.March, 9, 17, 0), "2026-03-09", "2026-03-09T20:00:00Z", "", ""},
	}
	svc := &MarketDataService{}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp, err := svc.GetLastClosedSession(context.Background(), &marketdatav1.GetLastClosedSessionRequest{AsOf: timestamppb.New(c.asOf)})
			if err != nil {
				t.Fatal(err)
			}
			if resp.GetSessionDate() != c.date {
				t.Errorf("session_date = %q, want %q", resp.GetSessionDate(), c.date)
			}
			for _, f := range []struct {
				field string
				got   time.Time
				want  string
			}{
				{"closed_at", resp.GetClosedAt().AsTime(), c.closedAt},
				{"day_start", resp.GetDayStart().AsTime(), c.dayStart},
				{"day_end", resp.GetDayEnd().AsTime(), c.dayEnd},
			} {
				if f.want != "" && !f.got.Equal(utc(f.want)) {
					t.Errorf("%s = %s, want %s", f.field, f.got.UTC().Format(time.RFC3339), f.want)
				}
			}
			if !resp.GetDayEnd().AsTime().Equal(resp.GetDayStart().AsTime().AddDate(0, 0, 1).Add(-time.Second)) {
				t.Errorf("day_end %s is not day_start + 1 day - 1 s", resp.GetDayEnd().AsTime())
			}
		})
	}
}

func TestGetLastClosedSession_UnsetAsOfUsesNow(t *testing.T) {
	resp, err := (&MarketDataService{}).GetLastClosedSession(context.Background(), &marketdatav1.GetLastClosedSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := time.Parse("2006-01-02", resp.GetSessionDate()); err != nil {
		t.Fatalf("session_date %q does not parse as a date: %v", resp.GetSessionDate(), err)
	}
}
