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
		{"executor sees executed", actorWith("executor"), domain.Request{ID: "request", RequesterID: "other", Status: domain.Executed}, nil, nil},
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

func TestList(t *testing.T) {
	first := Page{Number: 1, Size: DefaultPageSize}
	pending := Filter{Status: domain.PendingApproval, OldestFirst: true}
	all := Visibility{All: true}
	own := Visibility{OwnerID: "user"}
	executable := Visibility{Executable: true}
	for _, tt := range []struct {
		name    string
		actor   Actor
		filter  Filter
		page    Page
		want    ListQuery
		wantErr error
	}{
		{"approver lists all newest first", actorWith("approver"), Filter{}, first, ListQuery{Visibility: all, Limit: 20}, nil},
		{"requester lists own", actorWith("requester"), Filter{}, Page{3, 10}, ListQuery{Visibility: own, Limit: 10, Offset: 20}, nil},
		{"executor lists approved", actorWith("executor"), Filter{}, first, ListQuery{Visibility: executable, Limit: 20}, nil},
		{"filter keeps approver visibility", actorWith("approver"), pending, first,
			ListQuery{Visibility: all, Status: domain.PendingApproval, OldestFirst: true, Limit: 20}, nil},
		{"filter does not widen executor visibility", actorWith("executor"), pending, first,
			ListQuery{Visibility: executable, Status: domain.PendingApproval, OldestFirst: true, Limit: 20}, nil},
		{"rejected filter", actorWith("requester"), Filter{Status: domain.Rejected}, first,
			ListQuery{Visibility: own, Status: domain.Rejected, Limit: 20}, nil},
		{"requires authentication", Actor{}, Filter{}, first, ListQuery{}, ErrUnauthenticated},
		{"admin cannot list", actorWith("admin"), Filter{}, first, ListQuery{}, ErrForbidden},
		{"unknown status", actorWith("approver"), Filter{Status: "draft"}, first, ListQuery{}, ErrInvalidFilter},
		{"page zero", actorWith("approver"), Filter{}, Page{0, 20}, ListQuery{}, ErrInvalidPage},
		{"size zero", actorWith("approver"), Filter{}, Page{1, 0}, ListQuery{}, ErrInvalidPage},
		{"size above limit", actorWith("approver"), Filter{}, Page{1, MaxPageSize + 1}, ListQuery{}, ErrInvalidPage},
		{"offset overflow", actorWith("approver"), Filter{}, Page{math.MaxInt, 2}, ListQuery{}, ErrInvalidPage},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stub := &readerStub{}
			result, err := NewQueries(stub).List(t.Context(), tt.actor, tt.filter, tt.page)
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
