package financialsqlite

import (
	"errors"
	"path/filepath"
	"testing"

	app "ce-transactions/internal/application/financial"
	domain "ce-transactions/internal/domain/financial"
)

func createRequest(t *testing.T, service *app.Service, key string) (domain.Request, app.CreateInput) {
	t.Helper()
	input := app.CreateInput{Key: key, Details: domain.Details{AmountCents: 100, Beneficiary: "Example", Description: "Invoice"}}
	result, err := service.Create(t.Context(), requester("owner"), input)
	if err != nil {
		t.Fatal(err)
	}
	return result.Request, input
}

func TestDecisionWorkflow(t *testing.T) {
	ctx := t.Context()
	service, _ := openService(t, filepath.Join(t.TempDir(), "test.db"))
	for _, tt := range []struct {
		name   string
		action domain.Action
		reason string
		status domain.Status
		later  domain.Action
		actor  string
	}{
		{"approval", domain.Approve, "", domain.Approved, domain.Reject, "approver"},
		{"rejection", domain.Reject, "Duplicate invoice", domain.Rejected, domain.Approve, "approver"},
		{"own rejection", domain.Reject, "", domain.Rejected, domain.Approve, "owner"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request, _ := createRequest(t, service, tt.name)
			first, err := service.Decide(ctx, approver(tt.actor), request.ID, tt.action, tt.reason)
			if err != nil || first.Status != tt.status {
				t.Fatalf("first: %+v %v", first, err)
			}
			replay, err := service.Decide(ctx, approver(tt.actor), request.ID, tt.action, tt.reason)
			if err != nil || replay != first {
				t.Fatalf("replay: %+v %v", replay, err)
			}
			if _, err := service.Decide(ctx, approver("later"), request.ID, tt.later, ""); !errors.Is(err, domain.ErrDecisionConflict) {
				t.Fatalf("later decision: %v", err)
			}
			if _, err := service.Decide(ctx, approver("later"), request.ID, tt.action, tt.reason); !errors.Is(err, domain.ErrDecisionConflict) {
				t.Fatalf("repeated action by different approver: %v", err)
			}
		})
	}
}

func TestSelfApprovalLeavesRequestPending(t *testing.T) {
	ctx := t.Context()
	service, db := openService(t, filepath.Join(t.TempDir(), "test.db"))
	for _, tt := range []struct {
		name  string
		actor string
	}{
		{"requester with approver profile", "owner"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request, _ := createRequest(t, service, tt.name)
			if _, err := service.Decide(ctx, approver(tt.actor), request.ID, domain.Approve, ""); !errors.Is(err, domain.ErrSelfApproval) {
				t.Fatalf("self approval: %v", err)
			}
			var status domain.Status
			if err := db.QueryRowContext(ctx, "SELECT status FROM financial_requests WHERE id=?", request.ID).Scan(&status); err != nil || status != domain.PendingApproval {
				t.Fatalf("request status: %s, %v", status, err)
			}
			var decisions int
			if err := db.QueryRowContext(ctx, "SELECT count(*) FROM financial_request_decisions WHERE request_id=?", request.ID).Scan(&decisions); err != nil || decisions != 0 {
				t.Fatalf("decisions: %d, %v", decisions, err)
			}
		})
	}
}

func TestConcurrentApprovals(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "test.db")
	first, db := openService(t, path)
	second, _ := openService(t, path)
	request, input := createRequest(t, first, "create")

	type result struct {
		decision domain.Decision
		err      error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	for actor, service := range map[string]*app.Service{"first": first, "second": second} {
		go func() {
			<-start
			decision, err := service.Decide(ctx, approver(actor), request.ID, domain.Approve, "")
			results <- result{decision, err}
		}()
	}
	close(start)
	var approvals, conflicts int
	for range 2 {
		result := <-results
		switch {
		case errors.Is(result.err, domain.ErrDecisionConflict):
			conflicts++
		case result.err == nil && result.decision.Status == domain.Approved:
			approvals++
		default:
			t.Fatalf("concurrent decision: %+v %v", result.decision, result.err)
		}
	}
	if approvals != 1 || conflicts != 1 {
		t.Fatalf("got %d approvals and %d conflicts", approvals, conflicts)
	}
	var events int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM financial_request_events WHERE request_id=? AND event_type='ApprovalGranted'", request.ID).Scan(&events); err != nil || events != 1 {
		t.Fatalf("approval events: %d, %v", events, err)
	}
	replay, err := first.Create(ctx, requester("owner"), input)
	if err != nil || replay.Created || replay.Request != request {
		t.Fatalf("creation replay after approval: %+v %v", replay, err)
	}
}

func TestAuditFailureRollsBackDecision(t *testing.T) {
	ctx := t.Context()
	service, db := openService(t, filepath.Join(t.TempDir(), "test.db"))
	request, _ := createRequest(t, service, "request")
	if _, err := db.ExecContext(ctx, `
 CREATE TRIGGER reject_approval_audit BEFORE INSERT ON financial_request_events
 WHEN NEW.event_type='ApprovalGranted' BEGIN SELECT RAISE(ABORT, 'audit insert failed'); END;`); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Decide(ctx, approver("approver"), request.ID, domain.Approve, ""); err == nil {
		t.Fatal("expected audit failure")
	}
	var status domain.Status
	if err := db.QueryRowContext(ctx, "SELECT status FROM financial_requests WHERE id=?", request.ID).Scan(&status); err != nil || status != domain.PendingApproval {
		t.Fatalf("request status after rollback: %s, %v", status, err)
	}
	var decisions int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM financial_request_decisions WHERE request_id=?", request.ID).Scan(&decisions); err != nil || decisions != 0 {
		t.Fatalf("decisions after rollback: %d, %v", decisions, err)
	}
}
