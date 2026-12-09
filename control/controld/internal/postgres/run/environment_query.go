package pgrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/cofy-x/axern/control/controld/internal/postgres"
	environmentv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/environment/v1"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
)

func (s *Store) GetEnvironment(ctx context.Context, id string) (*environmentv1.Environment, error) {
	row := s.db.Pool().QueryRow(ctx, environmentSelectSQL()+` WHERE environment_id = $1`, strings.TrimSpace(id))
	env, err := scanEnvironment(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, grpcstatus.Errorf(codes.NotFound, "environment %q not found", id)
	}
	return env, err
}

func (s *Store) ListEnvironments(ctx context.Context, filter *environmentv1.ListFilter) ([]*environmentv1.Environment, string, error) {
	page, err := postgres.NewListPage(filter, "created_at", "environment_id")
	if err != nil {
		return nil, "", err
	}
	query := environmentSelectSQL() + ` WHERE TRUE`
	if namespace := strings.TrimSpace(filter.GetNamespace()); namespace != "" {
		query += ` AND namespace = @namespace`
		page.Args["namespace"] = namespace
	}
	if len(filter.GetLabels()) > 0 {
		labels, marshalErr := json.Marshal(filter.GetLabels())
		if marshalErr != nil {
			return nil, "", fmt.Errorf("marshal environment label filter: %w", marshalErr)
		}
		query += ` AND labels @> @labels::jsonb`
		page.Args["labels"] = string(labels)
	}
	rows, err := s.db.Pool().Query(ctx, query+page.Clause, page.Args)
	if err != nil {
		return nil, "", fmt.Errorf("query environments: %w", err)
	}
	return postgres.CollectPage(page, rows, scanEnvironment)
}
