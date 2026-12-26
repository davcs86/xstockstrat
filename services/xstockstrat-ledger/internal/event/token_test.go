package event_test

import (
	"errors"
	"testing"

	"github.com/xstockstrat/ledger/internal/event"
)

func TestParsePageToken_Valid(t *testing.T) {
	for token, want := range map[string]int64{
		"11":                  11,
		"0":                   0,
		"0000000000000000011": 11,
		"9223372036854775807": 9223372036854775807,
	} {
		seq, first, err := event.ParsePageToken(token)
		if err != nil || first || seq != want {
			t.Errorf("ParsePageToken(%q) = (%d, %v, %v), want (%d, false, nil)", token, seq, first, err, want)
		}
	}
}

func TestParsePageToken_EmptyIsTheFirstPage(t *testing.T) {
	seq, first, err := event.ParsePageToken("")
	if err != nil || !first || seq != 0 {
		t.Errorf(`ParsePageToken("") = (%d, %v, %v), want (0, true, nil)`, seq, first, err)
	}
}

func TestParsePageToken_Invalid(t *testing.T) {
	for _, token := range []string{
		"abc", "-1", "+1", "1e3", " 1", "1\n",
		"12345678901234567890",
		"9223372036854775808",
		"0b9c6f1e-2d3a-4b5c-8d7e-1f2a3b4c5d6e",
		"\u0661\u0661",
	} {
		seq, first, err := event.ParsePageToken(token)
		if !errors.Is(err, event.ErrInvalidPageToken) || first || seq != 0 {
			t.Errorf("ParsePageToken(%q) = (%d, %v, %v), want ErrInvalidPageToken", token, seq, first, err)
		}
	}
	if got := event.ErrInvalidPageToken.Error(); got != "invalid page_token" {
		t.Errorf("ErrInvalidPageToken = %q, want %q", got, "invalid page_token")
	}
}

func TestPageLimit(t *testing.T) {
	for requested, want := range map[int32]int{0: 100, -1: 100, 1: 1, 2: 2, 1000: 1000, 1001: 1000, 5000: 1000} {
		if got := event.PageLimit(requested); got != want {
			t.Errorf("PageLimit(%d) = %d, want %d", requested, got, want)
		}
	}
}

func TestBatchSizes(t *testing.T) {
	if event.DefaultPageSize != 100 || event.MaxPageSize != 1000 || event.ReplayBatchSize != 1000 || event.ExportBatchSize != 1000 {
		t.Errorf("sizes = %d/%d/%d/%d, want 100/1000/1000/1000",
			event.DefaultPageSize, event.MaxPageSize, event.ReplayBatchSize, event.ExportBatchSize)
	}
}
