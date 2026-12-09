package pgnodes

import (
	"context"
	"fmt"

	nodekernel "github.com/cofy-x/axern/control/controld/internal/kernel/node"
)

func (s *PGStore) Load(ctx context.Context) ([]*nodekernel.Record, error) {
	rows, err := s.db.Pool().Query(ctx, RecordSelect+` ORDER BY n.node_id`)
	if err != nil {
		return nil, fmt.Errorf("query nodes: %w", err)
	}
	defer rows.Close()

	records := make([]*nodekernel.Record, 0)
	for rows.Next() {
		record, err := ScanRecord(rows)
		if err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate nodes: %w", err)
	}
	return records, nil
}
