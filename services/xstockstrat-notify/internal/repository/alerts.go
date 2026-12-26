package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/xstockstrat/notify/internal/jscompat"
)

// NewAlert is one row of notify.alerts. Empty TargetUserID and CorrelationID are stored as NULL.
type NewAlert struct {
	ID            string
	Severity      int32
	Category      string
	Title         string
	Body          string
	SourceService string
	TargetUserID  string
	ContextJSON   string
	Tags          []string
	CorrelationID string
	CreatedAt     time.Time
}

// Alert is a stored alert as one user sees it.
type Alert struct {
	ID            string
	Severity      int32
	Category      string
	Title         string
	Body          string
	SourceService string
	TargetUserID  string
	Tags          []string
	CorrelationID string
	Acknowledged  bool
	CreatedAt     time.Time
	ReadAt        *time.Time // nil when unread
	ContextJSON   string     // set by GetAlert only
}

func (r *Repo) InsertAlert(ctx context.Context, a NewAlert) error {
	_, err := r.exec(ctx, `INSERT INTO notify.alerts
		   (alert_id, severity, category, title, body, source_service, target_user_id,
		    context, tags, correlation_id, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		a.ID, a.Severity, a.Category, a.Title, a.Body, a.SourceService, nullable(a.TargetUserID),
		a.ContextJSON, nonNil(a.Tags), nullable(a.CorrelationID), a.CreatedAt)
	return err
}

// AcknowledgeAlert reports false when no alert with this id is visible to userID.
func (r *Repo) AcknowledgeAlert(ctx context.Context, userID, alertID string) (bool, error) {
	n, err := r.exec(ctx, `UPDATE notify.alerts
		    SET acknowledged = true, acknowledged_by = $1, acknowledged_at = NOW()
		  WHERE alert_id = $2 AND (target_user_id = $1 OR target_user_id IS NULL)`, userID, alertID)
	return n > 0, err
}

// MarkRead keeps the first read_at. The join drops ids of no alert, since alert_reads has no foreign key;
// a malformed id fails the whole statement.
func (r *Repo) MarkRead(ctx context.Context, userID string, alertIDs []string) error {
	_, err := r.exec(ctx, `INSERT INTO notify.alert_reads (alert_id, user_id, read_at)
		 SELECT u.alert_id, $2, NOW()
		   FROM unnest($1::uuid[]) AS u(alert_id)
		   JOIN notify.alerts a ON a.alert_id = u.alert_id
		 ON CONFLICT DO NOTHING`, alertIDs, userID)
	return err
}

const alertColumns = `a.alert_id::text, a.severity, a.category, a.title, a.body, a.source_service,
	COALESCE(a.target_user_id, ''), a.tags, COALESCE(a.correlation_id, ''), a.acknowledged, a.created_at, ar.read_at`

const alertsSeenBy = ` FROM notify.alerts a
	LEFT JOIN notify.alert_reads ar ON ar.alert_id = a.alert_id AND ar.user_id = $1
	WHERE (a.target_user_id = $1 OR a.target_user_id IS NULL)`

func (a *Alert) targets() []any {
	return []any{&a.ID, &a.Severity, &a.Category, &a.Title, &a.Body, &a.SourceService,
		&a.TargetUserID, &a.Tags, &a.CorrelationID, &a.Acknowledged, &a.CreatedAt, &a.ReadAt}
}

func (a *Alert) truncateTimes() {
	a.CreatedAt = jscompat.TruncateMillis(a.CreatedAt)
	if a.ReadAt != nil {
		at := jscompat.TruncateMillis(*a.ReadAt)
		a.ReadAt = &at
	}
}

func scanAlert(row pgx.CollectableRow) (Alert, error) {
	var a Alert
	err := row.Scan(a.targets()...)
	a.truncateTimes()
	return a, err
}

// ListAlerts returns the newest alerts visible to userID and how many of all visible ones are unread.
// Both run in one batch, so no other statement of this service falls between them.
func (r *Repo) ListAlerts(ctx context.Context, userID string, limit int64, unreadOnly bool) (alerts []Alert, unread int64, err error) {
	list := `SELECT ` + alertColumns + alertsSeenBy
	if unreadOnly {
		list += ` AND ar.alert_id IS NULL`
	}
	batch := &pgx.Batch{}
	batch.Queue(list+` ORDER BY a.created_at DESC LIMIT $2`, userID, limit).Query(func(rows pgx.Rows) error {
		var err error
		alerts, err = pgx.CollectRows(rows, scanAlert)
		return err
	})
	batch.Queue(`SELECT COUNT(*)
		   FROM notify.alerts a
		  WHERE (a.target_user_id = $1 OR a.target_user_id IS NULL)
		    AND NOT EXISTS (
		      SELECT 1 FROM notify.alert_reads ar
		       WHERE ar.alert_id = a.alert_id AND ar.user_id = $1
		    )`, userID).QueryRow(func(row pgx.Row) error { return row.Scan(&unread) })
	if err := r.db.SendBatch(context.WithoutCancel(ctx), batch).Close(); err != nil {
		return nil, 0, err
	}
	return alerts, unread, nil
}

// GetAlert returns nil when no alert with this id is visible to userID.
func (r *Repo) GetAlert(ctx context.Context, userID, alertID string) (*Alert, error) {
	found, err := collect(ctx, r, func(row pgx.CollectableRow) (Alert, error) {
		var a Alert
		err := row.Scan(append(a.targets(), &a.ContextJSON)...)
		a.truncateTimes()
		return a, err
	}, `SELECT `+alertColumns+`, a.context::text`+alertsSeenBy+` AND a.alert_id = $2`, userID, alertID)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}
