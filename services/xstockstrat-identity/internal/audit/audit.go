// Package audit reports admin user changes and SSO links. It is best-effort: a failed report never
// fails or rolls back the change.
package audit

import (
	"context"
	"log/slog"
	"time"

	"github.com/xstockstrat/identity/internal/telemetry"
)

const refused = "13 INTERNAL: Request message serialization failure: Cannot convert undefined or null to object"

// Append must not call the ledger: no event was ever delivered, and starting is an open owner decision
// (docs/reports/2026-12-25-identity-audit-events-never-delivered-defect.md).
func Append(ctx context.Context, eventType string) {
	started := time.Now()
	telemetry.RecordAuditFailure(ctx, eventType)
	slog.ErrorContext(ctx, "ledger audit append failed (best-effort)", "eventType", eventType, "error", refused)
	telemetry.RecordAuditAppendDuration(ctx, time.Since(started).Seconds())
}
