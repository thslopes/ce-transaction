package financial

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	domain "ce-transactions/internal/domain/financial"
)

var (
	ErrUnauthenticated     = errors.New("authentication required")
	ErrForbidden           = errors.New("required profile missing")
	ErrRequestNotFound     = errors.New("financial request not found")
	ErrIdempotencyConflict = errors.New("idempotency key already used for different request data")
)

type Actor struct {
	ID       string
	Profiles []string
}

func (a Actor) AuthorizeCreation() error { return a.authorize("requester") }
func (a Actor) AuthorizeDecision() error { return a.authorize("approver") }
func (a Actor) AuthorizeExecution() error {
	return a.authorize("executor")
}

func (a Actor) authorize(profile string) error {
	if a.ID == "" {
		return ErrUnauthenticated
	}
	if !slices.Contains(a.Profiles, profile) {
		return ErrForbidden
	}
	return nil
}

type CreateInput struct {
	Key     string
	Details domain.Details
}

type CreateResult struct {
	Request domain.Request
	Created bool
}

// Transactions runs the entire operation against an isolated persistence session.
type Transactions interface {
	WithinTransaction(context.Context, func(Transaction) error) error
}

type Transaction interface {
	FindRequest(context.Context, string) (domain.Request, bool, error)
	FindByCreationKey(context.Context, string, string) (domain.Request, bool, error)
	InsertRequest(context.Context, string, domain.Request) error
	FindDecision(context.Context, string, string) (domain.Decision, bool, error)
	InsertDecision(context.Context, domain.Decision) error
	SetRequestStatus(context.Context, string, domain.Status) error
	FindExecution(context.Context, string) (domain.Execution, bool, error)
	InsertExecution(context.Context, domain.Execution) error
	AppendEvent(context.Context, domain.Event) error
}

type Service struct {
	transactions Transactions
	clock        func() time.Time
	newRequestID func() string
}

func NewService(transactions Transactions, clock func() time.Time, newRequestID func() string) *Service {
	return &Service{transactions: transactions, clock: clock, newRequestID: newRequestID}
}

func (s *Service) Create(ctx context.Context, actor Actor, input CreateInput) (CreateResult, error) {
	if err := actor.AuthorizeCreation(); err != nil {
		return CreateResult{}, err
	}
	request, err := domain.NewRequest(s.newRequestID(), actor.ID, input.Details, s.clock().UTC())
	if err != nil {
		return CreateResult{}, err
	}

	var created bool
	err = s.transactions.WithinTransaction(ctx, func(tx Transaction) error {
		original, found, err := tx.FindByCreationKey(ctx, actor.ID, input.Key)
		if err != nil {
			return err
		}
		if found {
			if original.Details != request.Details {
				return ErrIdempotencyConflict
			}
			// An idempotent replay returns the original creation response.
			original.Status = domain.PendingApproval
			request = original
			return nil
		}

		if err := tx.InsertRequest(ctx, input.Key, request); err != nil {
			return err
		}
		event := domain.Event{RequestID: request.ID, Type: domain.RequestCreated, ActorID: actor.ID, CreatedAt: request.CreatedAt}
		if err := tx.AppendEvent(ctx, event); err != nil {
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		return CreateResult{}, err
	}
	return CreateResult{Request: request, Created: created}, nil
}

func (s *Service) Decide(ctx context.Context, actor Actor, requestID string, action domain.Action, reason string) (domain.Decision, error) {
	if err := actor.AuthorizeDecision(); err != nil {
		return domain.Decision{}, err
	}
	reason = strings.TrimSpace(reason)

	var result domain.Decision
	err := s.transactions.WithinTransaction(ctx, func(tx Transaction) error {
		request, found, err := tx.FindRequest(ctx, requestID)
		if err != nil {
			return err
		}
		if !found {
			return ErrRequestNotFound
		}

		existing, found, err := tx.FindDecision(ctx, requestID, actor.ID)
		if err != nil {
			return err
		}
		if found {
			if existing.Action != action || existing.Reason != reason {
				return domain.ErrDecisionConflict
			}
			result = existing
			return nil
		}

		decision, event, err := request.Decide(actor.ID, action, reason, s.clock().UTC())
		if err != nil {
			return err
		}
		if err := tx.InsertDecision(ctx, decision); err != nil {
			return err
		}
		if err := tx.SetRequestStatus(ctx, requestID, decision.Status); err != nil {
			return err
		}
		if err := tx.AppendEvent(ctx, event); err != nil {
			return err
		}
		result = decision
		return nil
	})
	if err != nil {
		return domain.Decision{}, err
	}
	return result, nil
}

func (s *Service) Execute(ctx context.Context, actor Actor, requestID, note string) (domain.Execution, error) {
	if err := actor.AuthorizeExecution(); err != nil {
		return domain.Execution{}, err
	}
	note = strings.TrimSpace(note)

	var result domain.Execution
	err := s.transactions.WithinTransaction(ctx, func(tx Transaction) error {
		request, found, err := tx.FindRequest(ctx, requestID)
		if err != nil {
			return err
		}
		if !found {
			return ErrRequestNotFound
		}

		existing, found, err := tx.FindExecution(ctx, requestID)
		if err != nil {
			return err
		}
		if found {
			if existing.ExecutorID != actor.ID || existing.Note != note {
				return domain.ErrExecutionConflict
			}
			result = existing
			return nil
		}

		own, _, err := tx.FindDecision(ctx, requestID, actor.ID)
		if err != nil {
			return err
		}
		execution, event, err := request.Execute(actor.ID, own, note, s.clock().UTC())
		if err != nil {
			return err
		}
		if err := tx.InsertExecution(ctx, execution); err != nil {
			return err
		}
		if err := tx.SetRequestStatus(ctx, requestID, execution.Status); err != nil {
			return err
		}
		if err := tx.AppendEvent(ctx, event); err != nil {
			return err
		}
		result = execution
		return nil
	})
	if err != nil {
		return domain.Execution{}, err
	}
	return result, nil
}
