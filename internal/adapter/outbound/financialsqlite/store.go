package financialsqlite

import (
	"context"
	"database/sql"
	"errors"

	app "ce-transactions/internal/application/financial"
	domain "ce-transactions/internal/domain/financial"
)

type Store struct {
	db *sql.DB
}

func New(ctx context.Context, db *sql.DB) (*Store, error) {
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) WithinTransaction(ctx context.Context, run func(app.Transaction) error) error {
	// The SQLite connection configuration starts write transactions in IMMEDIATE mode.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := run(transaction{tx}); err != nil {
		return err
	}
	return tx.Commit()
}

type transaction struct {
	tx *sql.Tx
}

const requestColumns = "id, requester_id, status, currency, created_at, amount_cents, beneficiary, description"

// requestFields lists the scan destinations in requestColumns order.
func requestFields(request *domain.Request) []any {
	return []any{&request.ID, &request.RequesterID, &request.Status, &request.Currency, &request.CreatedAt,
		&request.Details.AmountCents, &request.Details.Beneficiary, &request.Details.Description}
}

func scanRequest(row *sql.Row) (domain.Request, bool, error) {
	var request domain.Request
	err := row.Scan(requestFields(&request)...)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Request{}, false, nil
	}
	return request, err == nil, err
}

func (t transaction) FindRequest(ctx context.Context, id string) (domain.Request, bool, error) {
	return scanRequest(t.tx.QueryRowContext(ctx, `SELECT `+requestColumns+` FROM financial_requests WHERE id=?`, id))
}

func (t transaction) FindByCreationKey(ctx context.Context, actorID, key string) (domain.Request, bool, error) {
	return scanRequest(t.tx.QueryRowContext(ctx, `SELECT `+requestColumns+` FROM financial_requests WHERE requester_id=? AND idempotency_key=?`, actorID, key))
}

func (t transaction) InsertRequest(ctx context.Context, key string, request domain.Request) error {
	_, err := t.tx.ExecContext(ctx, `
 INSERT INTO financial_requests (id, requester_id, status, currency, created_at, amount_cents, beneficiary, description, idempotency_key)
 VALUES (?,?,?,?,?,?,?,?,?)`, request.ID, request.RequesterID, request.Status, request.Currency, request.CreatedAt,
		request.Details.AmountCents, request.Details.Beneficiary, request.Details.Description, key)
	return err
}

func (t transaction) FindDecision(ctx context.Context, requestID, actorID string) (domain.Decision, bool, error) {
	decision := domain.Decision{RequestID: requestID, ApproverID: actorID}
	err := t.tx.QueryRowContext(ctx, `
 SELECT action,reason,resulting_status,created_at FROM financial_request_decisions WHERE request_id=? AND actor_id=?`, requestID, actorID).
		Scan(&decision.Action, &decision.Reason, &decision.Status, &decision.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Decision{}, false, nil
	}
	return decision, err == nil, err
}

func (t transaction) InsertDecision(ctx context.Context, d domain.Decision) error {
	_, err := t.tx.ExecContext(ctx, `
 INSERT INTO financial_request_decisions (request_id,actor_id,action,reason,resulting_status,created_at)
 VALUES (?,?,?,?,?,?)`, d.RequestID, d.ApproverID, d.Action, d.Reason, d.Status, d.CreatedAt)
	return err
}

func (t transaction) SetRequestStatus(ctx context.Context, id string, status domain.Status) error {
	_, err := t.tx.ExecContext(ctx, `UPDATE financial_requests SET status=? WHERE id=?`, status, id)
	return err
}

func (t transaction) AppendEvent(ctx context.Context, event domain.Event) error {
	_, err := t.tx.ExecContext(ctx, `
 INSERT INTO financial_request_events (request_id,event_type,actor_id,created_at)
 VALUES (?,?,?,?)`, event.RequestID, event.Type, event.ActorID, event.CreatedAt)
	return err
}

func (t transaction) FindExecution(ctx context.Context, requestID string) (domain.Execution, bool, error) {
	execution := domain.Execution{RequestID: requestID, Status: domain.Executed}
	err := t.tx.QueryRowContext(ctx, `SELECT executor_id,note,created_at FROM financial_request_executions WHERE request_id=?`, requestID).
		Scan(&execution.ExecutorID, &execution.Note, &execution.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Execution{}, false, nil
	}
	return execution, err == nil, err
}

func (t transaction) InsertExecution(ctx context.Context, e domain.Execution) error {
	_, err := t.tx.ExecContext(ctx, `
 INSERT INTO financial_request_executions (request_id,executor_id,note,created_at)
 VALUES (?,?,?,?)`, e.RequestID, e.ExecutorID, e.Note, e.CreatedAt)
	return err
}
