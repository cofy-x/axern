package pgadmin

import (
	"context"
	"fmt"

	accesskernel "github.com/cofy-x/axern/control/controld/internal/kernel/access"
	adminkernel "github.com/cofy-x/axern/control/controld/internal/kernel/admin"
	pgaudit "github.com/cofy-x/axern/control/controld/internal/postgres/audit"
	"github.com/jackc/pgx/v5"
)

func insertAdminAuditEvent(ctx context.Context, tx pgx.Tx, event adminkernel.AuditEvent) error {
	if actor, ok := accesskernel.ActorFromContext(ctx); ok {
		event.ActorPrincipalID = actor.Principal.ID
	}
	if err := pgaudit.Insert(ctx, tx, event); err != nil {
		return fmt.Errorf("insert admin audit event: %w", err)
	}
	return nil
}
