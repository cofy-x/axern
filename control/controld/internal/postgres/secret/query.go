package pgsecret

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/cofy-x/axern/control/controld/internal/postgres"
	secretv1 "github.com/cofy-x/axern/sdk/go/gen/axern/control/secret/v1"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
)

func (s *Store) Get(ctx context.Context, id string) (*secretv1.Secret, bool, error) {
	secret, _, err := s.getRecord(ctx, strings.TrimSpace(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return secret, true, nil
}

func (s *Store) List(ctx context.Context, filter *secretv1.SecretListFilter) ([]*secretv1.Secret, string, error) {
	page, err := postgres.NewListPage(filter, "created_at", "secret_id")
	if err != nil {
		return nil, "", err
	}
	query := `
		SELECT secret_id, namespace, type, data_keys, labels, created_at
		FROM secrets
		WHERE TRUE`
	if namespace := strings.TrimSpace(filter.GetNamespace()); namespace != "" {
		query += ` AND namespace = @namespace`
		page.Args["namespace"] = namespace
	}
	if filter.GetType() != secretv1.SecretType_SECRET_TYPE_UNSPECIFIED {
		query += ` AND type = @type`
		page.Args["type"] = filter.GetType().String()
	}
	if len(filter.GetLabels()) > 0 {
		labels, marshalErr := json.Marshal(filter.GetLabels())
		if marshalErr != nil {
			return nil, "", fmt.Errorf("marshal secret label filter: %w", marshalErr)
		}
		query += ` AND labels @> @labels::jsonb`
		page.Args["labels"] = string(labels)
	}
	rows, err := s.db.Pool().Query(ctx, query+page.Clause, page.Args)
	if err != nil {
		return nil, "", fmt.Errorf("query secrets: %w", err)
	}
	return postgres.CollectPage(page, rows, scanSecretMetadata)
}

func (s *Store) Delete(ctx context.Context, id string) (*secretv1.Secret, bool, error) {
	var deleted *secretv1.Secret
	err := s.db.WithTx(ctx, "tx", func(tx pgx.Tx) error {
		record, _, err := getRecordTx(ctx, tx, strings.TrimSpace(id))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM secrets WHERE secret_id = $1`, strings.TrimSpace(id)); err != nil {
			return fmt.Errorf("delete secret: %w", err)
		}
		deleted = record
		return nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, nil
		}
		if postgres.IsForeignKeyViolation(err) {
			return nil, false, grpcstatus.Errorf(codes.FailedPrecondition, "secret %q is still referenced by an Environment or active Run", id)
		}
		return nil, false, err
	}
	return deleted, true, nil
}

func (s *Store) getRecord(ctx context.Context, id string) (*secretv1.Secret, []byte, error) {
	return getRecordTx(ctx, s.db.Pool(), id)
}
