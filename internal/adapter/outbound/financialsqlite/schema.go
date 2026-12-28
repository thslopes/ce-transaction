package financialsqlite

const schema = `
 CREATE TABLE IF NOT EXISTS financial_requests (
   id TEXT PRIMARY KEY NOT NULL,
   requester_id TEXT NOT NULL,
   idempotency_key TEXT NOT NULL,
   amount_cents INTEGER NOT NULL CHECK (amount_cents > 0),
   beneficiary TEXT NOT NULL,
   description TEXT NOT NULL,
   currency TEXT NOT NULL,
   status TEXT NOT NULL,
   created_at DATETIME NOT NULL,
   UNIQUE (requester_id, idempotency_key)
 );
 CREATE TABLE IF NOT EXISTS financial_request_events (
   request_id TEXT NOT NULL,
   event_type TEXT NOT NULL,
   actor_id TEXT NOT NULL,
   created_at DATETIME NOT NULL,
   PRIMARY KEY (request_id, event_type)
 );
CREATE TABLE IF NOT EXISTS financial_request_decisions (
 request_id TEXT NOT NULL,
 actor_id TEXT NOT NULL,
 action TEXT NOT NULL CHECK (action IN ('approve','reject')),
 reason TEXT NOT NULL,
 resulting_status TEXT NOT NULL,
 created_at DATETIME NOT NULL,
 PRIMARY KEY (request_id, actor_id)
);
CREATE TABLE IF NOT EXISTS financial_request_executions (
 request_id TEXT PRIMARY KEY NOT NULL,
 executor_id TEXT NOT NULL,
 note TEXT NOT NULL,
 created_at DATETIME NOT NULL
);`
