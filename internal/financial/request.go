package financial

import (
	"database/sql"
	"errors"
	"time"

	"ce-transactions/internal/storage"
	"github.com/google/uuid"
)

var errConflict = errors.New("idempotency key already used for different request data")

type Input struct {
	AmountCents int64  `json:"amount_cents"`
	Beneficiary string `json:"beneficiary"`
	Description string `json:"description"`
}

type Request struct {
	ID          string    `json:"id"`
	RequesterID string    `json:"requester_id"`
	Status      string    `json:"status"`
	Currency    string    `json:"currency"`
	CreatedAt   time.Time `json:"created_at"`
	Input
}

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	db, err := storage.OpenSQLite(path)
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(`
 CREATE TABLE IF NOT EXISTS financial_requests (
   id TEXT PRIMARY KEY NOT NULL,
   requester_id TEXT NOT NULL,
   idempotency_key TEXT NOT NULL,
   amount_cents INTEGER NOT NULL CHECK (amount_cents > 0),
   beneficiary TEXT NOT NULL,
   description TEXT NOT NULL,
   currency TEXT NOT NULL,
   status TEXT NOT NULL,
   created_at DATETIME NOT NULL,
   UNIQUE (requester_id, idempotency_key)
 );
 CREATE TABLE IF NOT EXISTS financial_request_events (
   request_id TEXT NOT NULL,
   event_type TEXT NOT NULL,
   actor_id TEXT NOT NULL,
   created_at DATETIME NOT NULL,
   PRIMARY KEY (request_id, event_type)
 );`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Create(requesterID, key string, input Input) (Request, bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Request{}, false, err
	}
	defer tx.Rollback()

	now := time.Now().UTC()
	request := Request{
		ID: "req_" + uuid.NewString(), RequesterID: requesterID, Status: "pending_approval",
		Currency: "BRL", CreatedAt: now, Input: input,
	}
	result, err := tx.Exec(`
 INSERT INTO financial_requests (id, requester_id, idempotency_key, amount_cents, beneficiary, description, currency, status, created_at)
 VALUES (?,?,?,?,?,?,?,?,?)
 ON CONFLICT (requester_id, idempotency_key) DO NOTHING`,
		request.ID, requesterID, key, input.AmountCents, input.Beneficiary, input.Description, request.Currency, request.Status, now)
	if err != nil {
		return Request{}, false, err
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return Request{}, false, err
	}
	if inserted == 0 {
		err = tx.QueryRow(`
  SELECT id, amount_cents, beneficiary, description, currency, status, created_at
  FROM financial_requests WHERE requester_id=? AND idempotency_key=?`, requesterID, key).
			Scan(&request.ID, &request.AmountCents, &request.Beneficiary, &request.Description, &request.Currency, &request.Status, &request.CreatedAt)
		if err != nil {
			return Request{}, false, err
		}
		if request.Input != input {
			return Request{}, false, errConflict
		}
		return request, false, nil
	}
	if _, err := tx.Exec(`INSERT INTO financial_request_events (request_id,event_type,actor_id,created_at) VALUES (?,'RequestCreated',?,?)`, request.ID, requesterID, now); err != nil {
		return Request{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return Request{}, false, err
	}
	return request, true, nil
}
