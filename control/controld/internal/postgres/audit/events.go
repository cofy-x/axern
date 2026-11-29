package pgaudit

import (
	"context"
	"fmt"
	"strings"

	adminkernel "github.com/cofy-x/axern/control/controld/internal/kernel/admin"
	"github.com/cofy-x/axern/control/controld/internal/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Reader struct {
	db *postgres.DB
}

func NewReader(db *postgres.DB) *Reader {
	return &Reader{db: db}
}

// Insert appends an event in the same transaction as the mutation it records.
func Insert(ctx context.Context, tx pgx.Tx, event adminkernel.AuditEvent) error {
	if event.EventID == "" {
		event.EventID = "admaudit-" + uuid.NewString()
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO admin_audit_events (
			event_id, operation, target_type, target_id, operator_reason, actor_principal_id, created_at
		) VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7)
	`, event.EventID, event.Operation, event.TargetType, event.TargetID, event.OperatorReason, event.ActorPrincipalID, event.CreatedAt.UTC())
	return err
}

func (r *Reader) ListAdminAuditEvents(ctx context.Context, filter adminkernel.AuditEventFilter) ([]adminkernel.AuditEvent, error) {
	filter = adminkernel.NormalizeAuditEventFilter(filter)
	if err := adminkernel.ValidateAuditEventFilter(filter); err != nil {
		return nil, err
	}
	query := `
		SELECT event_id, operation, target_type, target_id, operator_reason, COALESCE(actor_principal_id, ''), created_at
		FROM admin_audit_events
	`
	where := make([]string, 0, 3)
	args := make([]any, 0, 4)
	if filter.Operation != "" {
		args = append(args, filter.Operation)
		where = append(where, fmt.Sprintf("operation = $%d", len(args)))
	}
	if filter.TargetType != "" {
		args = append(args, filter.TargetType)
		where = append(where, fmt.Sprintf("target_type = $%d", len(args)))
	}
	if filter.TargetID != "" {
		args = append(args, filter.TargetID)
		where = append(where, fmt.Sprintf("target_id = $%d", len(args)))
	}
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	args = append(args, filter.Limit)
	query += fmt.Sprintf(`
		ORDER BY created_at DESC, event_id DESC
		LIMIT $%d
	`, len(args))
	rows, err := r.db.Pool().Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query admin audit events: %w", err)
	}
	defer rows.Close()
	out := make([]adminkernel.AuditEvent, 0)
	for rows.Next() {
		var event adminkernel.AuditEvent
		if err := rows.Scan(
			&event.EventID,
			&event.Operation,
			&event.TargetType,
			&event.TargetID,
			&event.OperatorReason,
			&event.ActorPrincipalID,
			&event.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, event)
	}
	return out, rows.Err()
}
