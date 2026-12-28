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
	page app.RequestPage
	err  error
}

func (s queryStub) Get(context.Context, app.Actor, string) (domain.Request, error) {
	return domain.Request{ID: "req_1"}, s.err
}
func (s queryStub) List(context.Context, app.Actor, app.Page) (app.RequestPage, error) {
	return s.page, s.err
}
func (s queryStub) ApprovalQueue(context.Context, app.Actor, app.Page) (app.RequestPage, error) {
	return s.page, s.err
}
func (s queryStub) ExecutionQueue(context.Context, app.Actor, app.Page) (app.RequestPage, error) {
	return s.page, s.err
}

func TestQueryContract(t *testing.T) {
	one := app.RequestPage{Requests: []domain.Request{{ID: "req_1"}}, Total: 3}
	for _, tt := range []struct {
		name, path string
		stub       queryStub
		status     int
		contains   string
	}{
		{"detail", "/requests/req_1", queryStub{}, 200, `"id":"req_1"`},
		{"list", "/requests?page=2&page_size=1", queryStub{page: one}, 200, `"total":3,"page":2,"page_size":1`},
		{"default pagination", "/queues/approval", queryStub{page: one}, 200, `"page":1,"page_size":20`},
		{"empty queue", "/queues/execution", queryStub{}, 200, `"items":[]`},
		{"malformed page", "/requests?page=x", queryStub{}, 400, `"validation_error"`},
		{"invalid page", "/requests?page=0", queryStub{err: app.ErrInvalidPage}, 400, `"validation_error"`},
		{"unauthenticated", "/requests", queryStub{err: app.ErrUnauthenticated}, 401, `"unauthorized"`},
		{"forbidden", "/queues/approval", queryStub{err: app.ErrForbidden}, 403, `"forbidden"`},
		{"hidden or missing", "/requests/req_1", queryStub{err: app.ErrRequestNotFound}, 404, `"not_found"`},
		{"internal failure", "/requests", queryStub{err: errors.New("secret detail")}, 500, `"internal_error"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewQueryHandler(tt.stub, func(context.Context) app.Actor { return app.Actor{} })
			router := fiber.New()
			router.Get("/requests", handler.List)
			router.Get("/requests/:id", handler.Get)
			router.Get("/queues/approval", handler.ApprovalQueue)
			router.Get("/queues/execution", handler.ExecutionQueue)
			response, err := router.Test(httptest.NewRequest("GET", tt.path, nil))
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			data, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != tt.status || !strings.Contains(string(data), tt.contains) || strings.Contains(string(data), "secret") {
				t.Fatalf("got %d %s", response.StatusCode, data)
			}
		})
	}
}
