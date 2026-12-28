package financial

import (
	"context"
	"errors"
	"math"
	"testing"

	domain "ce-transactions/internal/domain/financial"
)

type readerStub struct {
	request domain.Request
	query   ListQuery
	calls   int
	err     error
}

func (r *readerStub) GetRequest(context.Context, string) (domain.Request, bool, error) {
	return r.request, r.request.ID != "", r.err
}

func (r *readerStub) ListRequests(_ context.Context, query ListQuery) ([]domain.Request, int, error) {
	r.query = query
	r.calls++
	return []domain.Request{r.request}, 7, r.err
}

func actorWith(profiles ...string) Actor { return Actor{ID: "user", Profiles: profiles} }

func TestGet(t *testing.T) {
	foreignPending := domain.Request{ID: "request", RequesterID: "other", Status: domain.PendingApproval}
	foreignApproved := foreignPending
	foreignApproved.Status = domain.Approved
	ownPending := foreignPending
	ownPending.RequesterID = "user"
	failure := errors.New("storage failure")
	for _, tt := range []struct {
		name    string
		actor   Actor
		request domain.Request
		err     error
		wantErr error
	}{
		{"requires authentication", Actor{}, foreignPending, nil, ErrUnauthenticated},
		{"admin alone is forbidden", actorWith("admin"), foreignPending, nil, ErrForbidden},
		{"approver sees any request", actorWith("approver"), foreignPending, nil, nil},
		{"requester sees own request", actorWith("requester"), ownPending, nil, nil},
		{"requester cannot see others", actorWith("requester"), foreignPending, nil, ErrRequestNotFound},
		{"executor sees approved", actorWith("executor"), foreignApproved, nil, nil},
		{"executor cannot see pending", actorWith("executor"), foreignPending, nil, ErrRequestNotFound},
		{"profiles are combined", actorWith("requester", "executor"), ownPending, nil, nil},
		{"missing request", actorWith("approver"), domain.Request{}, nil, ErrRequestNotFound},
		{"storage failure", actorWith("approver"), foreignPending, failure, failure},
	} {
		t.Run(tt.name, func(t *testing.T) {
			queries := NewQueries(&readerStub{request: tt.request, err: tt.err})
			request, err := queries.Get(t.Context(), tt.actor, "request")
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("got %v, want %v", err, tt.wantErr)
			}
			if err == nil && request != tt.request {
				t.Fatalf("unexpected request: %+v", request)
			}
		})
	}
}

func TestListings(t *testing.T) {
	first := Page{Number: 1, Size: DefaultPageSize}
	for _, tt := range []struct {
		name    string
		list    func(*Queries, context.Context, Actor, Page) (RequestPage, error)
		actor   Actor
		page    Page
		want    ListQuery
		wantErr error
	}{
		{"approver lists all newest first", (*Queries).List, actorWith("approver"), first,
			ListQuery{Visibility: Visibility{All: true}, Limit: 20}, nil},
		{"requester lists own", (*Queries).List, actorWith("requester"), Page{3, 10},
			ListQuery{Visibility: Visibility{OwnerID: "user"}, Limit: 10, Offset: 20}, nil},
		{"executor lists approved", (*Queries).List, actorWith("executor"), first,
			ListQuery{Visibility: Visibility{Status: domain.Approved}, Limit: 20}, nil},
		{"admin cannot list", (*Queries).List, actorWith("admin"), first, ListQuery{}, ErrForbidden},
		{"approval queue is oldest first", (*Queries).ApprovalQueue, actorWith("approver"), first,
			ListQuery{Visibility: Visibility{Status: domain.PendingApproval}, OldestFirst: true, Limit: 20}, nil},
		{"approval queue requires approver", (*Queries).ApprovalQueue, actorWith("requester", "executor"), first, ListQuery{}, ErrForbidden},
		{"execution queue is oldest first", (*Queries).ExecutionQueue, actorWith("executor"), first,
			ListQuery{Visibility: Visibility{Status: domain.Approved}, OldestFirst: true, Limit: 20}, nil},
		{"execution queue requires executor", (*Queries).ExecutionQueue, actorWith("approver"), first, ListQuery{}, ErrForbidden},
		{"queue requires authentication", (*Queries).ApprovalQueue, Actor{}, first, ListQuery{}, ErrUnauthenticated},
		{"page zero", (*Queries).List, actorWith("approver"), Page{0, 20}, ListQuery{}, ErrInvalidPage},
		{"size zero", (*Queries).List, actorWith("approver"), Page{1, 0}, ListQuery{}, ErrInvalidPage},
		{"size above limit", (*Queries).List, actorWith("approver"), Page{1, MaxPageSize + 1}, ListQuery{}, ErrInvalidPage},
		{"offset overflow", (*Queries).List, actorWith("approver"), Page{math.MaxInt, 2}, ListQuery{}, ErrInvalidPage},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stub := &readerStub{}
			result, err := tt.list(NewQueries(stub), t.Context(), tt.actor, tt.page)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("got %v, want %v", err, tt.wantErr)
			}
			if stub.query != tt.want {
				t.Fatalf("got query %+v, want %+v", stub.query, tt.want)
			}
			if err != nil && stub.calls != 0 {
				t.Fatal("reader must not be called")
			}
			if err == nil && result.Total != 7 {
				t.Fatalf("unexpected result: %+v", result)
			}
		})
	}
}
