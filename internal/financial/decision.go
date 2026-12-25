package financial

import (
	"database/sql"
	"errors"
	"time"
)

const (
	pendingApproval   = "pending_approval"
	partiallyApproved = "partially_approved"
	approved          = "approved"
	rejected          = "rejected"

	approveAction = "approve"
	rejectAction  = "reject"
)

var (
	errIneligible       = errors.New("approver is ineligible for this request")
	errRequestNotFound  = errors.New("financial request not found")
	errDecisionConflict = errors.New("decision conflicts with a recorded decision or the request status")
)

const decisionSchema = `
CREATE TABLE IF NOT EXISTS financial_request_decisions (
 request_id TEXT NOT NULL,
 actor_id TEXT NOT NULL,
 action TEXT NOT NULL CHECK (action IN ('approve','reject')),
 reason TEXT NOT NULL,
 resulting_status TEXT NOT NULL,
 created_at DATETIME NOT NULL,
 PRIMARY KEY (request_id, actor_id)
);`

type Decision struct {
	RequestID  string    `json:"request_id"`
	ApproverID string    `json:"approver_id"`
	Action     string    `json:"action"`
	Reason     string    `json:"reason,omitempty"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
}

// Decide records the decision and updates the request in the same transaction.
func (s *Store) Decide(requestID, actorID string, limit int64, action, reason string) (Decision, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Decision{}, err
	}
	defer tx.Rollback()

	var requesterID, status string
	var amount int64
	err = tx.QueryRow(`SELECT requester_id,status,amount_cents FROM financial_requests WHERE id=?`, requestID).Scan(&requesterID, &status, &amount)
	if errors.Is(err, sql.ErrNoRows) {
		return Decision{}, errRequestNotFound
	}
	if err != nil {
		return Decision{}, err
	}
	if requesterID == actorID || amount > limit {
		return Decision{}, errIneligible
	}

	decision := Decision{RequestID: requestID, ApproverID: actorID}
	err = tx.QueryRow(`SELECT action,reason,resulting_status,created_at FROM financial_request_decisions WHERE request_id=? AND actor_id=?`, requestID, actorID).
		Scan(&decision.Action, &decision.Reason, &decision.Status, &decision.CreatedAt)
	if err == nil {
		if decision.Action != action || decision.Reason != reason {
			return Decision{}, errDecisionConflict
		}
		return decision, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Decision{}, err
	}

	if status != pendingApproval && status != partiallyApproved {
		return Decision{}, errDecisionConflict
	}
	decision.Action = action
	decision.Reason = reason
	decision.CreatedAt = time.Now().UTC()
	switch action {
	case rejectAction:
		decision.Status = rejected
	case approveAction:
		decision.Status = partiallyApproved
		if status == partiallyApproved {
			decision.Status = approved
		}
	default:
		return Decision{}, errDecisionConflict
	}
	if _, err := tx.Exec(`INSERT INTO financial_request_decisions
 (request_id,actor_id,action,reason,resulting_status,created_at) VALUES (?,?,?,?,?,?)`,
		requestID, actorID, action, reason, decision.Status, decision.CreatedAt); err != nil {
		return Decision{}, err
	}
	if _, err := tx.Exec(`UPDATE financial_requests SET status=? WHERE id=?`, decision.Status, requestID); err != nil {
		return Decision{}, err
	}
	// Each decision is itself an audit record. Consolidation is a separate event.
	if decision.Status == approved {
		if _, err := tx.Exec(`INSERT INTO financial_request_events (request_id,event_type,actor_id,created_at) VALUES (?,'FullyApproved',?,?)`,
			requestID, actorID, decision.CreatedAt); err != nil {
			return Decision{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Decision{}, err
	}
	return decision, nil
}
