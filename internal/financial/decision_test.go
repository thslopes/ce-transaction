package financial

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestDecisionWorkflow(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	input := Input{AmountCents: 100, Beneficiary: "Example", Description: "Invoice"}
	req, _, err := store.Create("owner", "a", input)
	if err != nil {
		t.Fatal(err)
	}
	decide := func(actor string, limit int64, action, reason string) (Decision, error) {
		return store.Decide(req.ID, actor, limit, action, reason)
	}
	for _, actor := range []string{"owner", "limited"} {
		limit := int64(99)
		if actor == "owner" {
			limit = 100
		}
		if _, err := decide(actor, limit, "approve", ""); !errors.Is(err, errIneligible) {
			t.Fatalf("%s: %v", actor, err)
		}
	}
	first, err := decide("first", 100, "approve", "")
	if err != nil || first.Status != "partially_approved" {
		t.Fatalf("first: %+v %v", first, err)
	}
	second, err := decide("second", 101, "approve", "")
	if err != nil || second.Status != "approved" {
		t.Fatalf("second: %+v %v", second, err)
	}
	replay, err := decide("first", 100, "approve", "")
	if err != nil || replay != first {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	if _, err := decide("third", 101, "reject", "Duplicate invoice"); !errors.Is(err, errDecisionConflict) {
		t.Fatalf("final request: %v", err)
	}
	req, _, err = store.Create("owner", "b", input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decide("first", 100, "approve", ""); err != nil {
		t.Fatal(err)
	}
	rejected, err := decide("second", 100, "reject", "Duplicate invoice")
	if err != nil || rejected.Status != "rejected" {
		t.Fatalf("reject: %+v %v", rejected, err)
	}
	if _, err := decide("third", 100, "approve", ""); !errors.Is(err, errDecisionConflict) {
		t.Fatalf("approval after rejection: %v", err)
	}
}

func TestConcurrentApprovals(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	firstStore, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer firstStore.Close()
	secondStore, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer secondStore.Close()

	input := Input{AmountCents: 100, Beneficiary: "Example", Description: "Invoice"}
	request, _, err := firstStore.Create("owner", "create", input)
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		decision Decision
		err      error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	for actor, store := range map[string]*Store{"first": firstStore, "second": secondStore} {
		go func() {
			<-start
			decision, err := store.Decide(request.ID, actor, 100, approveAction, "")
			results <- result{decision, err}
		}()
	}
	close(start)
	statuses := map[string]int{}
	for range 2 {
		result := <-results
		if result.err != nil {
			t.Fatal(result.err)
		}
		statuses[result.decision.Status]++
	}
	if statuses[approved] != 1 || statuses[partiallyApproved] != 1 {
		t.Fatalf("approval statuses: %v", statuses)
	}
	var events int
	if err := firstStore.db.QueryRow("SELECT count(*) FROM financial_request_events WHERE request_id=? AND event_type='FullyApproved'", request.ID).Scan(&events); err != nil || events != 1 {
		t.Fatalf("consolidation events: %d, %v", events, err)
	}
	replay, created, err := firstStore.Create("owner", "create", input)
	if err != nil || created || replay != request {
		t.Fatalf("creation replay after approval: %+v %v %v", replay, created, err)
	}
}
