package financial

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestCreateAndReplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "requests.db")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	input := Input{AmountCents: 12000, Beneficiary: "Fornecedor", Description: "Fatura"}
	first, created, err := store.Create("requester", "key", input)
	if err != nil || !created || first.Status != "pending_approval" {
		t.Fatalf("create: %v %v %v", first, created, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	replay, created, err := store.Create("requester", "key", input)
	if err != nil || created || replay.ID != first.ID {
		t.Fatalf("replay: %v %v %v", replay, created, err)
	}
	changed := input
	changed.AmountCents++
	if _, _, err := store.Create("requester", "key", changed); !errors.Is(err, errConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	if _, created, err := store.Create("another", "key", input); err != nil || !created {
		t.Fatalf("key should be scoped to requester: %v", err)
	}
	var count int
	if err := store.db.QueryRow("SELECT count(*) FROM financial_request_events WHERE request_id=? AND event_type='RequestCreated'", first.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("audit count: %d, %v", count, err)
	}
}
