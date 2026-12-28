package financial

import (
	"context"
	"errors"
	"math"
	"slices"

	domain "ce-transactions/internal/domain/financial"
)

const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

var ErrInvalidPage = errors.New("invalid pagination")

// Visibility selects the requests matching any of its criteria. The zero value matches none.
type Visibility struct {
	All     bool
	OwnerID string
	Status  domain.Status
}

func (v Visibility) allows(request domain.Request) bool {
	return v.All ||
		(v.OwnerID != "" && request.RequesterID == v.OwnerID) ||
		(v.Status != "" && request.Status == v.Status)
}

type ListQuery struct {
	Visibility  Visibility
	OldestFirst bool
	Limit       int
	Offset      int
}

// Reader retrieves requests. List also returns the number of matches across all pages.
type Reader interface {
	GetRequest(context.Context, string) (domain.Request, bool, error)
	ListRequests(context.Context, ListQuery) ([]domain.Request, int, error)
}

type Page struct {
	Number int
	Size   int
}

type RequestPage struct {
	Requests []domain.Request
	Total    int
}

type Queries struct {
	reader Reader
}

func NewQueries(reader Reader) *Queries {
	return &Queries{reader: reader}
}

// visibility returns what the actor's profiles allow them to consult.
func (a Actor) visibility() (Visibility, error) {
	if a.ID == "" {
		return Visibility{}, ErrUnauthenticated
	}
	var visibility Visibility
	if slices.Contains(a.Profiles, "approver") {
		visibility.All = true
	}
	if slices.Contains(a.Profiles, "requester") {
		visibility.OwnerID = a.ID
	}
	if slices.Contains(a.Profiles, "executor") {
		visibility.Status = domain.Approved
	}
	if visibility == (Visibility{}) {
		return Visibility{}, ErrForbidden
	}
	return visibility, nil
}

func (q *Queries) Get(ctx context.Context, actor Actor, id string) (domain.Request, error) {
	visibility, err := actor.visibility()
	if err != nil {
		return domain.Request{}, err
	}
	request, found, err := q.reader.GetRequest(ctx, id)
	if err != nil {
		return domain.Request{}, err
	}
	// Hidden requests are reported as missing so their existence is not revealed.
	if !found || !visibility.allows(request) {
		return domain.Request{}, ErrRequestNotFound
	}
	return request, nil
}

func (q *Queries) List(ctx context.Context, actor Actor, page Page) (RequestPage, error) {
	visibility, err := actor.visibility()
	if err != nil {
		return RequestPage{}, err
	}
	return q.list(ctx, ListQuery{Visibility: visibility}, page)
}

// ApprovalQueue includes the actor's own requests, which they may reject but not approve.
func (q *Queries) ApprovalQueue(ctx context.Context, actor Actor, page Page) (RequestPage, error) {
	return q.queue(ctx, actor, "approver", domain.PendingApproval, page)
}

func (q *Queries) ExecutionQueue(ctx context.Context, actor Actor, page Page) (RequestPage, error) {
	return q.queue(ctx, actor, "executor", domain.Approved, page)
}

func (q *Queries) queue(ctx context.Context, actor Actor, profile string, status domain.Status, page Page) (RequestPage, error) {
	if err := actor.authorize(profile); err != nil {
		return RequestPage{}, err
	}
	return q.list(ctx, ListQuery{Visibility: Visibility{Status: status}, OldestFirst: true}, page)
}

func (q *Queries) list(ctx context.Context, query ListQuery, page Page) (RequestPage, error) {
	if page.Number < 1 || page.Size < 1 || page.Size > MaxPageSize || page.Number-1 > math.MaxInt/page.Size {
		return RequestPage{}, ErrInvalidPage
	}
	query.Limit = page.Size
	query.Offset = (page.Number - 1) * page.Size
	requests, total, err := q.reader.ListRequests(ctx, query)
	if err != nil {
		return RequestPage{}, err
	}
	return RequestPage{Requests: requests, Total: total}, nil
}
