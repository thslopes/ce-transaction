package financialhttp

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	app "ce-transactions/internal/application/financial"
	domain "ce-transactions/internal/domain/financial"
	"github.com/gofiber/fiber/v2"
)

type useCaseStub struct {
	result   app.CreateResult
	decision domain.Decision
	err      error
}

func (s useCaseStub) Create(context.Context, app.Actor, app.CreateInput) (app.CreateResult, error) {
	return s.result, s.err
}
func (s useCaseStub) Decide(context.Context, app.Actor, string, domain.Action, string) (domain.Decision, error) {
	return s.decision, s.err
}

func TestHTTPContract(t *testing.T) {
	requester := app.Actor{ID: "requester", Profiles: []string{"requester"}}
	approver := app.Actor{ID: "approver", Profiles: []string{"approver"}}
	createdAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	request := domain.Request{ID: "req_1", RequesterID: requester.ID, Status: domain.PendingApproval, Currency: "BRL", CreatedAt: createdAt, Details: domain.Details{AmountCents: 100, Beneficiary: "Vendor", Description: "Invoice"}}
	decision := domain.Decision{RequestID: request.ID, ApproverID: approver.ID, Action: domain.Reject, Status: domain.Rejected, CreatedAt: createdAt}
	const payload = `{"amount_cents":100,"beneficiary":"Vendor","description":"Invoice"}`
	for _, tt := range []struct {
		name, path, body, key string
		actor                 app.Actor
		useCases              useCaseStub
		status                int
		code                  string
		fields                map[string]any
	}{
		{name: "create flat response", path: "/requests", body: payload, key: "key", actor: requester, useCases: useCaseStub{result: app.CreateResult{Request: request, Created: true}}, status: 201,
			fields: map[string]any{"id": "req_1", "requester_id": "requester", "status": "pending_approval", "currency": "BRL", "amount_cents": float64(100), "beneficiary": "Vendor", "description": "Invoice", "created_at": createdAt.Format(time.RFC3339)}},
		{name: "replay", path: "/requests", body: payload, key: "key", actor: requester, useCases: useCaseStub{result: app.CreateResult{Request: request}}, status: 200},
		{name: "profile checked before binding", path: "/requests", body: "{", status: 403, actor: approver, code: "forbidden"},
		{name: "missing idempotency key", path: "/requests", body: payload, actor: requester, status: 400, code: "validation_error"},
		{name: "invalid JSON", path: "/requests", body: "{", key: "key", actor: requester, status: 400, code: "invalid_request"},
		{name: "invalid details", path: "/requests", body: payload, key: "key", actor: requester, useCases: useCaseStub{err: domain.ErrInvalidDetails}, status: 400, code: "validation_error"},
		{name: "idempotency conflict", path: "/requests", body: payload, key: "key", actor: requester, useCases: useCaseStub{err: app.ErrIdempotencyConflict}, status: 409, code: "conflict"},
		{name: "reject without reason", path: "/requests/req_1/reject", actor: approver, useCases: useCaseStub{decision: decision}, status: 200,
			fields: map[string]any{"request_id": "req_1", "approver_id": "approver", "action": "reject", "status": "rejected", "created_at": createdAt.Format(time.RFC3339)}},
		{name: "missing financial request", path: "/requests/req_1/approve", actor: approver, useCases: useCaseStub{err: app.ErrRequestNotFound}, status: 404, code: "not_found"},
		{name: "self approval", path: "/requests/req_1/approve", actor: approver, useCases: useCaseStub{err: domain.ErrSelfApproval}, status: 403, code: "forbidden"},
		{name: "decision conflict", path: "/requests/req_1/approve", actor: approver, useCases: useCaseStub{err: domain.ErrDecisionConflict}, status: 409, code: "conflict"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			handler := New(tt.useCases, func(context.Context) app.Actor { return tt.actor })
			router := fiber.New()
			router.Post("/requests", handler.Create)
			router.Post("/requests/:id/approve", handler.Approve)
			router.Post("/requests/:id/reject", handler.Reject)
			req := httptest.NewRequest("POST", tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", tt.key)
			response, err := router.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			data, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != tt.status {
				t.Fatalf("got %d, want %d: %s", response.StatusCode, tt.status, data)
			}
			var body map[string]any
			if err := json.Unmarshal(data, &body); err != nil {
				t.Fatal(err)
			}
			if tt.code != "" {
				obj, ok := body["error"].(map[string]any)
				if !ok || obj["code"] != tt.code {
					t.Fatalf("expected %s, got %s", tt.code, data)
				}
			}
			if tt.fields != nil && len(body) != len(tt.fields) {
				t.Fatalf("unexpected response shape: %s", data)
			}
			for field, want := range tt.fields {
				if body[field] != want {
					t.Errorf("%s: got %v, want %v", field, body[field], want)
				}
			}
		})
	}
}
