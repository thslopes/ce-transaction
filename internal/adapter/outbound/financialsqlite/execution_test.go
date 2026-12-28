package financialsqlite

import (
	"path/filepath"
	"testing"

	app "ce-transactions/internal/application/financial"
	domain "ce-transactions/internal/domain/financial"
)

func TestExecutionPersistence(t *testing.T) {
	ctx := t.Context()
	service, db := openService(t, filepath.Join(t.TempDir(), "test.db"))
	executor := app.Actor{ID: "executor", Profiles: []string{"executor"}}
	for _, tt := range []struct {
		name      string
		failAudit bool
		status    domain.Status
		rows      int
	}{
		{"records execution and audit", false, domain.Executed, 1},
		{"audit failure rolls back", true, domain.Approved, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request, _ := createRequest(t, service, tt.name)
			if _, err := service.Decide(ctx, approver("approver"), request.ID, domain.Approve, ""); err != nil {
				t.Fatal(err)
			}
			if tt.failAudit {
				if _, err := db.ExecContext(ctx, `
 CREATE TRIGGER reject_execution_audit BEFORE INSERT ON financial_request_events
 WHEN NEW.event_type='RequestExecuted' BEGIN SELECT RAISE(ABORT, 'audit insert failed'); END;`); err != nil {
					t.Fatal(err)
				}
			}
			first, err := service.Execute(ctx, executor, request.ID, "paid")
			if (err != nil) != tt.failAudit {
				t.Fatalf("execute: %v", err)
			}
			if !tt.failAudit {
				replay, err := service.Execute(ctx, executor, request.ID, "paid")
				if err != nil || replay != first {
					t.Fatalf("replay: %+v %v", replay, err)
				}
			}
			var status domain.Status
			if err := db.QueryRowContext(ctx, "SELECT status FROM financial_requests WHERE id=?", request.ID).Scan(&status); err != nil || status != tt.status {
				t.Fatalf("status: %s, %v", status, err)
			}
			for _, query := range []string{
				"SELECT count(*) FROM financial_request_executions WHERE request_id=?",
				"SELECT count(*) FROM financial_request_events WHERE request_id=? AND event_type='RequestExecuted'",
			} {
				var rows int
				if err := db.QueryRowContext(ctx, query, request.ID).Scan(&rows); err != nil || rows != tt.rows {
					t.Fatalf("%s: %d, %v", query, rows, err)
				}
			}
		})
	}
}
