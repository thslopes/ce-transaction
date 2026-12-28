package financial

import (
	"errors"
	"testing"
	"time"
)

func TestNewRequest(t *testing.T) {
	for _, tt := range []struct {
		name    string
		details Details
		want    Details
		wantErr error
	}{
		{"valid and normalized", Details{100, "  Vendor ", " Invoice "}, Details{100, "Vendor", "Invoice"}, nil},
		{"zero amount", Details{0, "Vendor", "Invoice"}, Details{}, ErrInvalidDetails},
		{"blank beneficiary", Details{100, " ", "Invoice"}, Details{}, ErrInvalidDetails},
		{"blank description", Details{100, "Vendor", " "}, Details{}, ErrInvalidDetails},
	} {
		t.Run(tt.name, func(t *testing.T) {
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			request, err := NewRequest("request", "owner", tt.details, now)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("got %v, want %v", err, tt.wantErr)
			}
			if err == nil && (request.Details != tt.want || request.Status != PendingApproval || request.Currency != "BRL" || request.CreatedAt != now) {
				t.Fatalf("unexpected request: %+v", request)
			}
		})
	}
}

func TestDecisionTransition(t *testing.T) {
	for _, tt := range []struct {
		name    string
		status  Status
		actor   string
		action  Action
		want    Status
		event   EventType
		wantErr error
	}{
		{"approval", PendingApproval, "approver", Approve, Approved, ApprovalGranted, nil},
		{"rejection", PendingApproval, "approver", Reject, Rejected, ApprovalRejected, nil},
		{"already approved", Approved, "approver", Reject, "", "", ErrDecisionConflict},
		{"already rejected", Rejected, "approver", Approve, "", "", ErrDecisionConflict},
		{"unknown action", PendingApproval, "approver", "unknown", "", "", ErrDecisionConflict},
		{"own approval", PendingApproval, "owner", Approve, "", "", ErrSelfApproval},
		{"own rejection", PendingApproval, "owner", Reject, Rejected, ApprovalRejected, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request := Request{ID: "request", RequesterID: "owner", Status: tt.status}
			decision, event, err := request.Decide(tt.actor, tt.action, "", time.Time{})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("got %v, want %v", err, tt.wantErr)
			}
			if decision.Status != tt.want || event.Type != tt.event {
				t.Fatalf("got %+v, %+v", decision, event)
			}
		})
	}
}
