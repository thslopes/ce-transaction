package financial

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

type Status string
type Action string
type EventType string

const (
	PendingApproval Status = "pending_approval"
	Approved        Status = "approved"
	Rejected        Status = "rejected"
	Executed        Status = "executed"

	Approve Action = "approve"
	Reject  Action = "reject"

	RequestCreated   EventType = "RequestCreated"
	ApprovalGranted  EventType = "ApprovalGranted"
	ApprovalRejected EventType = "ApprovalRejected"
	RequestExecuted  EventType = "RequestExecuted"
)

var (
	ErrInvalidDetails    = errors.New("invalid financial request details")
	ErrDecisionConflict  = errors.New("decision conflicts with a recorded decision or the request status")
	ErrSelfApproval      = errors.New("requester cannot approve their own request")
	ErrSelfExecution     = errors.New("requester or approver cannot execute the request")
	ErrExecutionConflict = errors.New("execution conflicts with a recorded execution or the request status")
)

type Details struct {
	AmountCents int64
	Beneficiary string
	Description string
}

type Request struct {
	ID          string
	RequesterID string
	Status      Status
	Currency    string
	CreatedAt   time.Time
	Details     Details
}

type Decision struct {
	RequestID  string
	ApproverID string
	Action     Action
	Reason     string
	Status     Status
	CreatedAt  time.Time
}

type Execution struct {
	RequestID  string
	ExecutorID string
	Note       string
	Status     Status
	CreatedAt  time.Time
}

type Event struct {
	RequestID string
	Type      EventType
	ActorID   string
	CreatedAt time.Time
}

func NewRequest(id, requesterID string, details Details, now time.Time) (Request, error) {
	details.Beneficiary = strings.TrimSpace(details.Beneficiary)
	details.Description = strings.TrimSpace(details.Description)
	if details.AmountCents <= 0 || details.Beneficiary == "" || utf8.RuneCountInString(details.Beneficiary) > 200 ||
		details.Description == "" || utf8.RuneCountInString(details.Description) > 1000 {
		return Request{}, ErrInvalidDetails
	}
	return Request{
		ID: id, RequesterID: requesterID, Status: PendingApproval, Currency: "BRL",
		CreatedAt: now, Details: details,
	}, nil
}

func (r Request) Decide(actorID string, action Action, reason string, now time.Time) (Decision, Event, error) {
	if action == Approve && actorID == r.RequesterID {
		return Decision{}, Event{}, ErrSelfApproval
	}
	if r.Status != PendingApproval {
		return Decision{}, Event{}, ErrDecisionConflict
	}
	decision := Decision{RequestID: r.ID, ApproverID: actorID, Action: action, Reason: reason, CreatedAt: now}
	event := Event{RequestID: r.ID, ActorID: actorID, CreatedAt: now}
	switch action {
	case Approve:
		decision.Status = Approved
		event.Type = ApprovalGranted
	case Reject:
		decision.Status = Rejected
		event.Type = ApprovalRejected
	default:
		return Decision{}, Event{}, ErrDecisionConflict
	}
	return decision, event, nil
}

// Execute marks an approved request as executed. own is the executor's decision on
// this request, or the zero value when they made none.
func (r Request) Execute(executorID string, own Decision, note string, now time.Time) (Execution, Event, error) {
	if executorID == r.RequesterID || own.Action == Approve {
		return Execution{}, Event{}, ErrSelfExecution
	}
	if r.Status != Approved {
		return Execution{}, Event{}, ErrExecutionConflict
	}
	execution := Execution{RequestID: r.ID, ExecutorID: executorID, Note: note, Status: Executed, CreatedAt: now}
	event := Event{RequestID: r.ID, Type: RequestExecuted, ActorID: executorID, CreatedAt: now}
	return execution, event, nil
}
