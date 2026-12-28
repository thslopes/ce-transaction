package financialhttp

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	app "ce-transactions/internal/application/financial"
	domain "ce-transactions/internal/domain/financial"
	"github.com/gofiber/fiber/v2"
)

type queryStub struct {
	page   app.RequestPage
	err    error
	filter *app.Filter
}

func (s queryStub) Get(context.Context, app.Actor, string) (domain.Request, error) {
	return domain.Request{ID: "req_1"}, s.err
}
func (s queryStub) List(_ context.Context, _ app.Actor, filter app.Filter, _ app.Page) (app.RequestPage, error) {
	if s.filter != nil {
		*s.filter = filter
	}
	return s.page, s.err
}

func TestQueryContract(t *testing.T) {
	one := app.RequestPage{Requests: []domain.Request{{ID: "req_1"}}, Total: 3}
	for _, tt := range []struct {
		name, path string
		stub       queryStub
		status     int
		contains   string
		filter     app.Filter
	}{
		{"detail", "/requests/req_1", queryStub{}, 200, `"id":"req_1"`, app.Filter{}},
		{"list", "/requests?page=2&page_size=1", queryStub{page: one}, 200, `"total":3,"page":2,"page_size":1`, app.Filter{}},
		{"default pagination", "/requests", queryStub{page: one}, 200, `"page":1,"page_size":20`, app.Filter{}},
		{"status oldest first", "/requests?status=pending_approval&order=oldest", queryStub{}, 200, `"items":[]`,
			app.Filter{Status: domain.PendingApproval, OldestFirst: true}},
		{"status newest first", "/requests?status=approved&order=newest", queryStub{}, 200, `"items":[]`, app.Filter{Status: domain.Approved}},
		{"invalid order", "/requests?order=random", queryStub{}, 400, `"validation_error"`, app.Filter{}},
		{"invalid status", "/requests?status=x", queryStub{err: app.ErrInvalidFilter}, 400, `"validation_error"`, app.Filter{Status: "x"}},
		{"malformed page", "/requests?page=x", queryStub{}, 400, `"validation_error"`, app.Filter{}},
		{"invalid page", "/requests?page=0", queryStub{err: app.ErrInvalidPage}, 400, `"validation_error"`, app.Filter{}},
		{"unauthenticated", "/requests", queryStub{err: app.ErrUnauthenticated}, 401, `"unauthorized"`, app.Filter{}},
		{"forbidden", "/requests", queryStub{err: app.ErrForbidden}, 403, `"forbidden"`, app.Filter{}},
		{"hidden or missing", "/requests/req_1", queryStub{err: app.ErrRequestNotFound}, 404, `"not_found"`, app.Filter{}},
		{"internal failure", "/requests", queryStub{err: errors.New("secret detail")}, 500, `"internal_error"`, app.Filter{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var filter app.Filter
			tt.stub.filter = &filter
			handler := NewQueryHandler(tt.stub, func(context.Context) app.Actor { return app.Actor{} })
			router := fiber.New()
			router.Get("/requests", handler.List)
			router.Get("/requests/:id", handler.Get)
			response, err := router.Test(httptest.NewRequest("GET", tt.path, nil))
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			data, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != tt.status || !strings.Contains(string(data), tt.contains) || strings.Contains(string(data), "secret") || filter != tt.filter {
				t.Fatalf("got %d %s, filter %+v", response.StatusCode, data, filter)
			}
		})
	}
}
