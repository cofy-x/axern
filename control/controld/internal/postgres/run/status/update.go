// Package pgrunstatus persists Run status changes inside the transaction
// that owns the associated Allocation transition.
package pgrunstatus

import (
	"context"
	"fmt"
	"time"

	commonv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/common/v1"
	runv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/run/v1"
	"github.com/cofy-x/axern/sdk/go/runstate"
	"github.com/jackc/pgx/v5"
)

type Observation struct {
	Status         runv1.RunStatus
	ExitCode       *int32
	DiagnosticCode commonv1.WorkloadDiagnosticCode
	Message        string
}

func Report(ctx context.Context, tx pgx.Tx, runID string, observation Observation, now time.Time) error {
	_, err := update(ctx, tx, runID, observation.Status, now,
		`, exit_code = @exit, diagnostic_code = @diagnostic, message = @message`,
		pgx.NamedArgs{"exit": observation.ExitCode, "diagnostic": observation.DiagnosticCode.String(), "message": observation.Message})
	return err
}

func Cancel(ctx context.Context, tx pgx.Tx, runID string, now time.Time) error {
	_, err := update(ctx, tx, runID, runv1.RunStatus_RUN_STATUS_CANCELLED, now, "", pgx.NamedArgs{})
	return err
}

func FailStartup(ctx context.Context, tx pgx.Tx, runID, message string, now time.Time) (bool, error) {
	return update(ctx, tx, runID, runv1.RunStatus_RUN_STATUS_FAILED, now,
		`, diagnostic_code = @diagnostic, message = @message`,
		pgx.NamedArgs{"diagnostic": commonv1.WorkloadDiagnosticCode_WORKLOAD_DIAGNOSTIC_CODE_RUNTIME_START_ERROR.String(), "message": message})
}

// The caller's Allocation lock serializes lifecycle changes. A Run owns its
// required Secret references until its status becomes terminal.
func update(ctx context.Context, tx pgx.Tx, runID string, status runv1.RunStatus, now time.Time, fields string, args pgx.NamedArgs) (bool, error) {
	args["run_id"] = runID
	args["status"] = status.String()
	args["now"] = now.UTC()
	args["terminal"] = runstate.TerminalNames()
	tag, err := tx.Exec(ctx, `UPDATE runs SET status = @status, updated_at = @now, version = version + 1`+fields+
		` WHERE run_id = @run_id AND status <> ALL(@terminal::text[])`, args)
	if err != nil {
		return false, err
	}
	if runstate.IsTerminal(status) {
		if _, err := tx.Exec(ctx, `DELETE FROM run_secret_references WHERE run_id = $1`, runID); err != nil {
			return false, fmt.Errorf("delete run Secret references: %w", err)
		}
	}
	return tag.RowsAffected() != 0, nil
}
