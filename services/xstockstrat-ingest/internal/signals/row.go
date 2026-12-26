// Package signals validates, stores and announces external signals.
package signals

import "time"

// Row is an ingest.newsletter_signals row to insert. A nil Conviction means "not given" (INGEST-4).
type Row struct {
	Owner      string
	Source     string
	Symbol     string
	Direction  string
	Conviction *float64
	ValidFrom  time.Time
	ValidUntil *time.Time
	Headline   string
	RawURL     string
	Tags       []string
}

// Stored is a row read back.
type Stored struct {
	Row
	ID         int64
	IngestedAt time.Time
}

// Scope selects whose signals or sources a read returns.
type Scope int

const (
	ScopeOwnAndSystem Scope = iota
	ScopeOwn
	ScopeSystem
)

// Query filters stored signals; an empty string or nil time does not narrow.
type Query struct {
	Owner     string
	Scope     Scope
	Source    string
	Symbol    string
	Direction string
	// ActiveBy and ActiveSince keep rows valid from no later than the first and until no earlier than
	// the second.
	ActiveBy    *time.Time
	ActiveSince *time.Time
	Limit       int32
	Offset      string // decimal text: PostgreSQL judges its range
}
