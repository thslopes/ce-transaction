package financialsqlite

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	app "ce-transactions/internal/application/financial"
	domain "ce-transactions/internal/domain/financial"
)

func TestReadRequests(t *testing.T) {
	ctx := t.Context()
	_, db := openService(t, filepath.Join(t.TempDir(), "test.db"))
	store, err := New(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	seed := []domain.Request{
		{ID: "a", RequesterID: "alice", Status: domain.PendingApproval, CreatedAt: base},
		{ID: "b", RequesterID: "bob", Status: domain.Approved, CreatedAt: base.Add(500 * time.Millisecond)},
		{ID: "c", RequesterID: "alice", Status: domain.Rejected, CreatedAt: base.Add(520 * time.Millisecond)},
		{ID: "d", RequesterID: "bob", Status: domain.PendingApproval, CreatedAt: base.Add(time.Second)},
	}
	for _, request := range seed {
		request.Currency = "BRL"
		request.Details = domain.Details{AmountCents: 100, Beneficiary: "Vendor", Description: "Invoice"}
		err := store.WithinTransaction(ctx, func(tx app.Transaction) error {
			return tx.InsertRequest(context.Background(), request.ID, request)
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, tt := range []struct {
		name  string
		query app.ListQuery
		want  []string
		total int
	}{
		{"all newest first", app.ListQuery{Visibility: app.Visibility{All: true}, Limit: 10}, []string{"d", "c", "b", "a"}, 4},
		{"all oldest first", app.ListQuery{Visibility: app.Visibility{All: true}, OldestFirst: true, Limit: 10}, []string{"a", "b", "c", "d"}, 4},
		{"owner", app.ListQuery{Visibility: app.Visibility{OwnerID: "alice"}, Limit: 10}, []string{"c", "a"}, 2},
		{"status", app.ListQuery{Visibility: app.Visibility{All: true}, Status: domain.PendingApproval, OldestFirst: true, Limit: 10}, []string{"a", "d"}, 2},
		{"owner or status", app.ListQuery{Visibility: app.Visibility{OwnerID: "alice", Executable: true}, Limit: 10}, []string{"c", "b", "a"}, 3},
		{"filter within all", app.ListQuery{Visibility: app.Visibility{All: true}, Status: domain.PendingApproval, OldestFirst: true, Limit: 10}, []string{"a", "d"}, 2},
		{"filter narrows owner", app.ListQuery{Visibility: app.Visibility{OwnerID: "alice"}, Status: domain.PendingApproval, Limit: 10}, []string{"a"}, 1},
		{"filter cannot widen visibility", app.ListQuery{Visibility: app.Visibility{Executable: true}, Status: domain.PendingApproval, Limit: 10}, nil, 0},
		{"executable", app.ListQuery{Visibility: app.Visibility{Executable: true}, Limit: 10}, []string{"b"}, 1},
		{"second page", app.ListQuery{Visibility: app.Visibility{All: true}, Limit: 3, Offset: 3}, []string{"a"}, 4},
		{"past the end", app.ListQuery{Visibility: app.Visibility{All: true}, Limit: 3, Offset: 9}, nil, 4},
		{"empty visibility", app.ListQuery{Limit: 10}, nil, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			requests, total, err := store.ListRequests(ctx, tt.query)
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, request := range requests {
				ids = append(ids, request.ID)
			}
			if !slices.Equal(ids, tt.want) || total != tt.total {
				t.Fatalf("got %v (total %d), want %v (total %d)", ids, total, tt.want, tt.total)
			}
		})
	}

	for _, tt := range []struct {
		name  string
		id    string
		found bool
	}{
		{"existing", "a", true},
		{"missing", "unknown", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request, found, err := store.GetRequest(ctx, tt.id)
			if err != nil || found != tt.found {
				t.Fatalf("got %+v %v %v", request, found, err)
			}
			if found && (request.ID != tt.id || !request.CreatedAt.Equal(base) || request.Details.AmountCents != 100) {
				t.Fatalf("unexpected request: %+v", request)
			}
		})
	}
}
