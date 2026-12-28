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

var (
	ErrInvalidPage   = errors.New("invalid pagination")
	ErrInvalidFilter = errors.New("invalid status filter")
)

// Visibility selects the requests matching any of its criteria. The zero value matches none.
type Visibility struct {
	All     bool
	OwnerID string
	// Executable matches approved and executed requests.
	Executable bool
}

func (v Visibility) allows(request domain.Request) bool {
	return v.All ||
		(v.OwnerID != "" && request.RequesterID == v.OwnerID) ||
		(v.Executable && (request.Status == domain.Approved || request.Status == domain.Executed))
}

// Filter narrows a listing. It never widens what the actor is allowed to see.
type Filter struct {
	Status      domain.Status
	OldestFirst bool
}

type ListQuery struct {
	Visibility  Visibility
	Status      domain.Status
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
		visibility.Executable = true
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

func (q *Queries) List(ctx context.Context, actor Actor, filter Filter, page Page) (RequestPage, error) {
	visibility, err := actor.visibility()
	if err != nil {
		return RequestPage{}, err
	}
	switch filter.Status {
	case "", domain.PendingApproval, domain.Approved, domain.Rejected, domain.Executed:
	default:
		return RequestPage{}, ErrInvalidFilter
	}
	if page.Number < 1 || page.Size < 1 || page.Size > MaxPageSize || page.Number-1 > math.MaxInt/page.Size {
		return RequestPage{}, ErrInvalidPage
	}
	requests, total, err := q.reader.ListRequests(ctx, ListQuery{
		Visibility: visibility, Status: filter.Status, OldestFirst: filter.OldestFirst,
		Limit: page.Size, Offset: (page.Number - 1) * page.Size,
	})
	if err != nil {
		return RequestPage{}, err
	}
	return RequestPage{Requests: requests, Total: total}, nil
}
