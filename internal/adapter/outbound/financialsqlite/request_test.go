package financialsqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	app "ce-transactions/internal/application/financial"
	domain "ce-transactions/internal/domain/financial"
	sqliteinfra "ce-transactions/internal/infrastructure/sqlite"
	"github.com/google/uuid"
)

func openService(t *testing.T, path string) (*app.Service, *sql.DB) {
	t.Helper()
	db, err := sqliteinfra.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := New(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	return app.NewService(store, time.Now, uuid.NewString), db
}

func requester(id string) app.Actor { return app.Actor{ID: id, Profiles: []string{"requester"}} }
func approver(id string) app.Actor  { return app.Actor{ID: id, Profiles: []string{"approver"}} }

func TestCreateAndReplay(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "requests.db")
	service, db := openService(t, path)
	input := app.CreateInput{Key: "key", Details: domain.Details{AmountCents: 12000, Beneficiary: "Fornecedor", Description: "Fatura"}}
	first, err := service.Create(ctx, requester("requester"), input)
	if err != nil || !first.Created || first.Request.Status != domain.PendingApproval {
		t.Fatalf("create: %+v %v", first, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	service, db = openService(t, path)
	replay, err := service.Create(ctx, requester("requester"), input)
	if err != nil || replay.Created || replay.Request != first.Request {
		t.Fatalf("replay: %+v %v", replay, err)
	}

	changed := input
	changed.Details.AmountCents++
	if _, err := service.Create(ctx, requester("requester"), changed); !errors.Is(err, app.ErrIdempotencyConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	if result, err := service.Create(ctx, requester("another"), input); err != nil || !result.Created {
		t.Fatalf("key should be scoped to requester: %+v %v", result, err)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM financial_request_events WHERE request_id=? AND event_type='RequestCreated'", first.Request.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("audit count: %d, %v", count, err)
	}
}
