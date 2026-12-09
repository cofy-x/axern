package postgres

import (
	"fmt"

	"github.com/cofy-x/axern/control/controld/internal/kernel/pagecursor"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type pageRequest interface {
	GetCursor() string
	GetPageSize() int32
}

type ListPage struct {
	Clause string
	Args   pgx.NamedArgs
	size   int
}

// NewListPage builds the keyset and ordering clause that follows a list's WHERE
// filters. Column names come from the store's SELECT. Cursor values are bound.
func NewListPage(request pageRequest, createdAtColumn, idColumn string) (ListPage, error) {
	cursor, err := pagecursor.Decode(request.GetCursor())
	if err != nil {
		return ListPage{}, err
	}
	size := pagecursor.PageSize(request.GetPageSize())
	page := ListPage{size: size, Args: pgx.NamedArgs{"pageLimit": size + 1}}
	if !cursor.CreatedAt.IsZero() {
		page.Clause = fmt.Sprintf(" AND (%s, %s) < (@pageTime, @pageID)", createdAtColumn, idColumn)
		page.Args["pageTime"], page.Args["pageID"] = cursor.CreatedAt, cursor.ID
	}
	page.Clause += fmt.Sprintf(" ORDER BY %s DESC, %s DESC LIMIT @pageLimit", createdAtColumn, idColumn)
	return page, nil
}

type pageResource interface {
	GetCreatedAt() *timestamppb.Timestamp
	GetID() string
}

// CollectPage consumes and closes the query rows. The lookahead row proves
// another page exists. Only the last returned row contributes to its cursor.
func CollectPage[T pageResource](page ListPage, rows pgx.Rows, scan func(pgx.Row) (T, error)) ([]T, string, error) {
	defer rows.Close()
	items := make([]T, 0)
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, "", err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(items) <= page.size {
		return items, "", nil
	}
	items = items[:page.size]
	last := items[len(items)-1]
	return items, pagecursor.Encode(last.GetCreatedAt().AsTime(), last.GetID()), nil
}
