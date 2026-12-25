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
	decide := func(actor, action, reason string) (Decision, error) {
		return store.Decide(req.ID, actor, action, reason)
	}
	first, err := decide("owner", "approve", "")
	if err != nil || first.Status != approved {
		t.Fatalf("first: %+v %v", first, err)
	}
	if _, err := decide("second", "approve", ""); !errors.Is(err, errDecisionConflict) {
		t.Fatalf("already approved: %v", err)
	}
	replay, err := decide("owner", "approve", "")
	if err != nil || replay != first {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	if _, err := decide("third", "reject", "Duplicate invoice"); !errors.Is(err, errDecisionConflict) {
		t.Fatalf("final request: %v", err)
	}
	req, _, err = store.Create("owner", "b", input)
	if err != nil {
		t.Fatal(err)
	}
	rejected, err := decide("second", "reject", "Duplicate invoice")
	if err != nil || rejected.Status != "rejected" {
		t.Fatalf("reject: %+v %v", rejected, err)
	}
	if _, err := decide("third", "approve", ""); !errors.Is(err, errDecisionConflict) {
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
			decision, err := store.Decide(request.ID, actor, approveAction, "")
			results <- result{decision, err}
		}()
	}
	close(start)
	var approvals, conflicts int
	for range 2 {
		result := <-results
		switch {
		case errors.Is(result.err, errDecisionConflict):
			conflicts++
		case result.err == nil && result.decision.Status == approved:
			approvals++
		default:
			t.Fatalf("concurrent decision: %+v %v", result.decision, result.err)
		}
	}
	if approvals != 1 || conflicts != 1 {
		t.Fatalf("got %d approvals and %d conflicts", approvals, conflicts)
	}
	var events int
	if err := firstStore.db.QueryRow("SELECT count(*) FROM financial_request_events WHERE request_id=? AND event_type='ApprovalGranted'", request.ID).Scan(&events); err != nil || events != 1 {
		t.Fatalf("approval events: %d, %v", events, err)
	}
	replay, created, err := firstStore.Create("owner", "create", input)
	if err != nil || created || replay != request {
		t.Fatalf("creation replay after approval: %+v %v %v", replay, created, err)
	}
}
