package pgrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	runkernel "github.com/cofy-x/axern/control/controld/internal/kernel/run"
	"github.com/cofy-x/axern/control/controld/internal/postgres"
	runv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/run/v1"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
)

func (s *Store) GetRun(ctx context.Context, id string) (*runv1.Run, error) {
	run, err := scanRun(s.db.Pool().QueryRow(ctx, runSelectSQL()+` WHERE r.run_id = $1`, strings.TrimSpace(id)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, grpcstatus.Errorf(codes.NotFound, "run %q not found", id)
	}
	return run, err
}

func (s *Store) WatchRun(ctx context.Context, id string, afterVersion int64) (*runv1.Run, error) {
	id = strings.TrimSpace(id)
	subscription, err := s.runWatches.Subscribe(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("subscribe run changes: %w", err)
	}
	defer subscription.Close()
	for {
		run, err := s.GetRun(ctx, id)
		if err != nil {
			// pgx may surface a socket read/write error when cancellation races
			// an in-flight query. The public watch contract is owned by the
			// caller context, so preserve that stable cause when it is known.
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			return nil, err
		}
		if run.GetVersion() > afterVersion || runkernel.IsWatchComplete(run) {
			return run, nil
		}
		if err := subscription.Wait(ctx); err != nil {
			return nil, err
		}
	}
}

func (s *Store) ListRuns(ctx context.Context, filter *runv1.RunListFilter) ([]*runv1.Run, string, error) {
	page, err := postgres.NewListPage(filter, "r.created_at", "r.run_id")
	if err != nil {
		return nil, "", err
	}
	query := runSelectSQL() + ` WHERE TRUE`
	if namespace := strings.TrimSpace(filter.GetNamespace()); namespace != "" {
		query += ` AND r.namespace = @namespace`
		page.Args["namespace"] = namespace
	}
	if len(filter.GetStatuses()) > 0 {
		statuses := make([]string, 0, len(filter.GetStatuses()))
		for _, status := range filter.GetStatuses() {
			statuses = append(statuses, status.String())
		}
		query += ` AND r.status = ANY(@statuses)`
		page.Args["statuses"] = statuses
	}
	if len(filter.GetLabels()) > 0 {
		labels, marshalErr := json.Marshal(filter.GetLabels())
		if marshalErr != nil {
			return nil, "", fmt.Errorf("marshal run label filter: %w", marshalErr)
		}
		query += ` AND r.labels @> @labels::jsonb`
		page.Args["labels"] = string(labels)
	}
	rows, err := s.db.Pool().Query(ctx, query+page.Clause, page.Args)
	if err != nil {
		return nil, "", fmt.Errorf("query runs: %w", err)
	}
	return postgres.CollectPage(page, rows, scanRun)
}
