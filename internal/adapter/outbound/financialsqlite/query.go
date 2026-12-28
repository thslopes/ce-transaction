package financialsqlite

import (
	"context"

	app "ce-transactions/internal/application/financial"
	domain "ce-transactions/internal/domain/financial"
)

const visibleRequests = ` FROM financial_requests WHERE (? OR (? <> '' AND requester_id=?) OR (? AND status IN (?,?))) AND (? = '' OR status=?)`

func (s *Store) GetRequest(ctx context.Context, id string) (domain.Request, bool, error) {
	return scanRequest(s.db.QueryRowContext(ctx, `SELECT `+requestColumns+` FROM financial_requests WHERE id=?`, id))
}

func (s *Store) ListRequests(ctx context.Context, query app.ListQuery) ([]domain.Request, int, error) {
	v := query.Visibility
	args := []any{v.All, v.OwnerID, v.OwnerID, v.Executable, domain.Approved, domain.Executed, query.Status, query.Status}
	order := " ORDER BY created_at DESC, id DESC"
	if query.OldestFirst {
		order = " ORDER BY created_at ASC, id ASC"
	}

	// A single transaction keeps the total consistent with the returned page.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()

	var total int
	if err := tx.QueryRowContext(ctx, `SELECT count(*)`+visibleRequests, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+requestColumns+visibleRequests+order+` LIMIT ? OFFSET ?`,
		append(args, query.Limit, query.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var requests []domain.Request
	for rows.Next() {
		var request domain.Request
		if err := rows.Scan(requestFields(&request)...); err != nil {
			return nil, 0, err
		}
		requests = append(requests, request)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return requests, total, nil
}
