package financial

import (
	"context"
	"errors"
	"testing"
	"time"

	domain "ce-transactions/internal/domain/financial"
)

type transactionStub struct {
	request  domain.Request
	original domain.Request
	decision domain.Decision
	event    domain.Event
	writes   int
}

func (t *transactionStub) WithinTransaction(_ context.Context, run func(Transaction) error) error {
	return run(t)
}
func (t *transactionStub) FindRequest(context.Context, string) (domain.Request, bool, error) {
	return t.request, t.request.ID != "", nil
}
func (t *transactionStub) FindByCreationKey(context.Context, string, string) (domain.Request, bool, error) {
	return t.original, t.original.ID != "", nil
}
func (t *transactionStub) InsertRequest(_ context.Context, _ string, request domain.Request) error {
	t.request = request
	t.writes++
	return nil
}
func (t *transactionStub) FindDecision(context.Context, string, string) (domain.Decision, bool, error) {
	return t.decision, t.decision.RequestID != "", nil
}
func (t *transactionStub) InsertDecision(_ context.Context, d domain.Decision) error {
	t.decision = d
	t.writes++
	return nil
}
func (t *transactionStub) SetRequestStatus(_ context.Context, _ string, status domain.Status) error {
	t.request.Status = status
	t.writes++
	return nil
}
func (t *transactionStub) AppendEvent(_ context.Context, event domain.Event) error {
	t.event = event
	t.writes++
	return nil
}

func TestCreate(t *testing.T) {
	details := domain.Details{AmountCents: 100, Beneficiary: "Vendor", Description: "Invoice"}
	original := domain.Request{ID: "previous", Status: domain.Approved, Details: details}
	conflicting := original
	conflicting.Details.AmountCents++
	for _, tt := range []struct {
		name        string
		actor       Actor
		original    domain.Request
		wantID      string
		wantCreated bool
		wantErr     error
	}{
		{"requires authentication", Actor{}, domain.Request{}, "", false, ErrUnauthenticated},
		{"requires requester profile", Actor{ID: "user"}, domain.Request{}, "", false, ErrForbidden},
		{"creates request and audit event", Actor{"user", []string{"requester"}}, domain.Request{}, "new", true, nil},
		{"replays creation status", Actor{"user", []string{"requester"}}, original, "previous", false, nil},
		{"conflicts on changed data", Actor{"user", []string{"requester"}}, conflicting, "", false, ErrIdempotencyConflict},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stub := &transactionStub{original: tt.original}
			service := NewService(stub, func() time.Time { return time.Unix(1, 0) }, func() string { return "new" })
			result, err := service.Create(t.Context(), tt.actor, CreateInput{Key: "key", Details: details})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("got %v, want %v", err, tt.wantErr)
			}
			if result.Request.ID != tt.wantID || result.Created != tt.wantCreated {
				t.Fatalf("unexpected result: %+v", result)
			}
			if err == nil && result.Request.Status != domain.PendingApproval {
				t.Fatalf("unexpected status: %s", result.Request.Status)
			}
			if tt.wantCreated {
				if stub.writes != 2 || stub.event.Type != domain.RequestCreated || stub.event.RequestID != result.Request.ID {
					t.Fatalf("unexpected writes: %+v", stub)
				}
			} else if stub.writes != 0 {
				t.Fatalf("expected no writes, got %d", stub.writes)
			}
		})
	}
}

func TestDecide(t *testing.T) {
	actor := Actor{"approver", []string{"approver"}}
	pending := domain.Request{ID: "request", Status: domain.PendingApproval}
	finalized := pending
	finalized.Status = domain.Approved
	own := pending
	own.RequesterID = actor.ID
	recorded := domain.Decision{RequestID: "request", Action: domain.Approve, Status: domain.Approved}
	for _, tt := range []struct {
		name      string
		actor     Actor
		request   domain.Request
		previous  domain.Decision
		action    domain.Action
		want      domain.Status
		wantEvent domain.EventType
		wantErr   error
	}{
		{"requires approver profile", Actor{ID: "requester"}, pending, domain.Decision{}, domain.Approve, "", "", ErrForbidden},
		{"rejects missing request", actor, domain.Request{}, domain.Decision{}, domain.Approve, "", "", ErrRequestNotFound},
		{"approves directly", actor, pending, domain.Decision{}, domain.Approve, domain.Approved, domain.ApprovalGranted, nil},
		{"rejects pending request", actor, pending, domain.Decision{}, domain.Reject, domain.Rejected, domain.ApprovalRejected, nil},
		{"blocks approval of own request", actor, own, domain.Decision{}, domain.Approve, "", "", domain.ErrSelfApproval},
		{"allows rejection of own request", actor, own, domain.Decision{}, domain.Reject, domain.Rejected, domain.ApprovalRejected, nil},
		{"replays recorded decision", actor, finalized, recorded, domain.Approve, domain.Approved, "", nil},
		{"rejects a change of decision", actor, finalized, recorded, domain.Reject, "", "", domain.ErrDecisionConflict},
		{"rejects a new decision after approval", actor, finalized, domain.Decision{}, domain.Approve, "", "", domain.ErrDecisionConflict},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stub := &transactionStub{request: tt.request, decision: tt.previous}
			service := NewService(stub, func() time.Time { return time.Unix(1, 0) }, func() string { return "new" })
			decision, err := service.Decide(t.Context(), tt.actor, "request", tt.action, "")
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("got %v, want %v", err, tt.wantErr)
			}
			if decision.Status != tt.want {
				t.Fatalf("unexpected decision: %+v", decision)
			}
			if tt.wantEvent != "" {
				if stub.writes != 3 || stub.event.Type != tt.wantEvent || stub.request.Status != tt.want {
					t.Fatalf("unexpected writes: %+v", stub)
				}
			} else if stub.writes != 0 {
				t.Fatalf("expected no writes, got %d", stub.writes)
			}
		})
	}
}
