package jobqueue

import (
	"context"
	"database/sql"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Store handles all job queue persistence. All public methods are safe for concurrent use.
type Store struct {
	db       *sql.DB
	dequeueMu sync.Mutex // guards Dequeue — ensures only one goroutine claims a job at a time
}

func NewStore(db *sql.DB) (*Store, error) {
	s := &Store{db: db}
	if err := s.init(); err != nil {
		return nil, err
	}
	// On startup, recover any jobs that were left in_progress by a previous crashed run.
	// This is what makes the system crash-tolerant. We re-queue them so workers pick them
	// up again. Note: this means delivery is "at-least-once" — processors must be idempotent
	// or tolerate duplicate execution.
	if err := s.recoverStuckJobs(); err != nil {
		return nil, err
	}
	return s, nil
}

// init creates the schema. Each statement is executed separately because
// go-sqlite3 does not support multiple statements in a single Exec call.
func (s *Store) init() error {
	stmts := []string{
		// jobs — one row per logical unit of work.
		//
		// idempotency_key: optional caller-supplied dedup key. If a non-dead/non-completed
		// job with this key already exists, Enqueue returns it instead of inserting a duplicate.
		`CREATE TABLE IF NOT EXISTS jobs (
			id               TEXT    PRIMARY KEY,
			type             TEXT    NOT NULL,
			kind             TEXT    NOT NULL DEFAULT 'async',
			payload          TEXT    NOT NULL,
			status           TEXT    NOT NULL,
			idempotency_key  TEXT    UNIQUE,
			created_at       DATETIME NOT NULL,
			updated_at       DATETIME NOT NULL,
			scheduled_at     DATETIME NOT NULL,
			run_at           DATETIME NOT NULL,
			retries          INTEGER  NOT NULL DEFAULT 0,
			max_retries      INTEGER  NOT NULL DEFAULT 3,
			last_error       TEXT
		)`,
		// Primary poll index: status + run_at is the hot path for the dequeue query.
		`CREATE INDEX IF NOT EXISTS idx_jobs_poll ON jobs (status, run_at)`,
		// Allows quick "show me all scheduled jobs" lookups.
		`CREATE INDEX IF NOT EXISTS idx_jobs_kind ON jobs (kind, status)`,

		// job_transaction — immutable audit trail, one row per execution attempt.
		// finished_at is null while the job is running, set on complete or failure.
		// next retry time lives on jobs.run_at — not duplicated here.
		`CREATE TABLE IF NOT EXISTS job_transaction (
			id            TEXT    PRIMARY KEY,
			job_id        TEXT    NOT NULL REFERENCES jobs(id),
			worker_id     TEXT    NOT NULL,
			status        TEXT    NOT NULL,
			attempt       INTEGER NOT NULL,
			started_at    DATETIME NOT NULL,
			finished_at   DATETIME,
			error_message TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_jt_job_id ON job_transaction (job_id, attempt)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// recoverStuckJobs re-queues any jobs that were left in_progress when the process
// previously crashed. Without this, crashed-worker jobs would remain in_progress forever.
//
// Trade-off: this makes the system "at-least-once" — a job that was mid-execution
// when the crash happened will run again. Each processor is therefore expected to
// be idempotent, or the application must tolerate duplicate side-effects.
func (s *Store) recoverStuckJobs() error {
	now := time.Now().UTC()
	result, err := s.db.Exec(
		`UPDATE jobs SET status = ?, run_at = ?, updated_at = ? WHERE status = ?`,
		string(StateQueued), now, now, string(StateInProgress),
	)
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n > 0 {
		// log will be called from server startup context
		_ = n // caller can check store metrics if needed; logging happens in server.go
	}
	return nil
}

// RecoveredCount lets the server log how many stuck jobs were recovered at startup.
func (s *Store) RecoveredCount() int {
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE status = ?`, string(StateQueued)).Scan(&n)
	return n
}

// EnqueueParams holds all options for enqueuing a new job.
type EnqueueParams struct {
	Type            string
	Kind            JobKind
	Payload         string
	MaxRetries      int
	ScheduledAt     *time.Time // nil → run immediately
	IdempotencyKey  string     // optional; if set, duplicate requests return the existing job
}

// Enqueue inserts a new job in the queued state.
//
// Idempotency: if IdempotencyKey is non-empty and a job with that key already
// exists in a non-terminal state (not dead/completed), the existing job is
// returned instead of inserting a duplicate. This gives callers safe retry semantics:
// retrying a failed HTTP request will not double-enqueue the same work.
func (s *Store) Enqueue(p EnqueueParams) (*Job, error) {
	// Idempotency check — before any INSERT
	if p.IdempotencyKey != "" {
		existing, err := s.getByIdempotencyKey(p.IdempotencyKey)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return existing, nil // dedup: return the original job
		}
	}

	now := time.Now().UTC()

	kind := p.Kind
	if kind == "" {
		kind = KindAsync
	}

	scheduledAt := now
	if p.ScheduledAt != nil && p.ScheduledAt.After(now) {
		scheduledAt = p.ScheduledAt.UTC()
		kind = KindScheduled
	}

	maxRetries := p.MaxRetries
	if maxRetries <= 0 {
		maxRetries = 3
	}

	var idempotencyKey *string
	if p.IdempotencyKey != "" {
		k := p.IdempotencyKey
		idempotencyKey = &k
	}

	job := &Job{
		ID:             uuid.New().String(),
		Type:           p.Type,
		Kind:           kind,
		Payload:        p.Payload,
		Status:         StateQueued,
		IdempotencyKey: p.IdempotencyKey,
		CreatedAt:      now,
		UpdatedAt:      now,
		ScheduledAt:    scheduledAt,
		RunAt:          scheduledAt,
		Retries:        0,
		MaxRetries:     maxRetries,
	}

	_, err := s.db.Exec(
		`INSERT INTO jobs
		 (id, type, kind, payload, status, idempotency_key,
		  created_at, updated_at, scheduled_at, run_at, retries, max_retries, last_error)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		job.ID, job.Type, string(job.Kind), job.Payload, string(job.Status), idempotencyKey,
		job.CreatedAt, job.UpdatedAt, job.ScheduledAt, job.RunAt,
		job.Retries, job.MaxRetries, "",
	)
	if err != nil {
		return nil, err
	}
	return job, nil
}

// getByIdempotencyKey finds an active (non-terminal) job by its idempotency key.
// Returns nil if not found or if the existing job is completed/dead (key can be reused).
func (s *Store) getByIdempotencyKey(key string) (*Job, error) {
	var job Job
	var lastError sql.NullString
	var idempotencyKey sql.NullString
	err := s.db.QueryRow(
		`SELECT id, type, kind, payload, status, COALESCE(idempotency_key,''),
		        created_at, updated_at, scheduled_at, run_at, retries, max_retries, last_error
		 FROM jobs
		 WHERE idempotency_key = ?
		   AND status NOT IN (?, ?)
		 LIMIT 1`,
		key, string(StateCompleted), string(StateDead),
	).Scan(
		&job.ID, &job.Type, &job.Kind, &job.Payload, &job.Status, &idempotencyKey,
		&job.CreatedAt, &job.UpdatedAt,
		&job.ScheduledAt, &job.RunAt,
		&job.Retries, &job.MaxRetries, &lastError,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if lastError.Valid {
		job.LastError = lastError.String
	}
	if idempotencyKey.Valid {
		job.IdempotencyKey = idempotencyKey.String
	}
	return &job, nil
}

// Dequeue atomically claims one eligible queued job for the given worker.
//
// Concurrency strategy (two layers):
//  1. In-process sync.Mutex (dequeueMu): since all workers run in the same Go
//     process, this is the first and cheapest gate. It guarantees only one goroutine
//     is inside the SELECT+UPDATE block at a time — no two workers can read the
//     same job_id from the DB.
//  2. SQLite transaction: provides durability. Even if this node crashed between
//     the UPDATE and the Commit, the transaction would roll back on reconnect
//     and the job would still be visible as 'queued'.
//
// Why not rely on SQLite's serialization alone? sql.TxOptions{} defaults to
// DEFERRED isolation in SQLite, which only acquires a write lock at first write.
// Two goroutines could both complete the SELECT before either writes, seeing the
// same job. The mutex eliminates this window entirely within a single process.
func (s *Store) Dequeue(workerID string) (*Job, *JobTransaction, error) {
	// Layer 1: in-process mutex — prevents any other worker goroutine from
	// starting a dequeue while this one is in progress.
	s.dequeueMu.Lock()
	defer s.dequeueMu.Unlock()

	tx, err := s.db.BeginTx(context.Background(), &sql.TxOptions{})
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback() //nolint:errcheck

	now := time.Now().UTC()

	// Find the earliest eligible job (FIFO)
	var jobID string
	err = tx.QueryRow(
		`SELECT id FROM jobs WHERE status = ? AND run_at <= ? ORDER BY run_at ASC LIMIT 1`,
		string(StateQueued), now,
	).Scan(&jobID)
	if err == sql.ErrNoRows {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}

	// Claim it
	if _, err = tx.Exec(
		`UPDATE jobs SET status = ?, updated_at = ? WHERE id = ?`,
		string(StateInProgress), now, jobID,
	); err != nil {
		return nil, nil, err
	}

	// Read the full row back
	var job Job
	var lastError sql.NullString
	var idempotencyKey sql.NullString
	err = tx.QueryRow(
		`SELECT id, type, kind, payload, status, COALESCE(idempotency_key,''),
		        created_at, updated_at, scheduled_at, run_at,
		        retries, max_retries, last_error
		 FROM jobs WHERE id = ?`, jobID,
	).Scan(
		&job.ID, &job.Type, &job.Kind, &job.Payload, &job.Status, &idempotencyKey,
		&job.CreatedAt, &job.UpdatedAt,
		&job.ScheduledAt, &job.RunAt,
		&job.Retries, &job.MaxRetries, &lastError,
	)
	if err != nil {
		return nil, nil, err
	}
	if lastError.Valid {
		job.LastError = lastError.String
	}
	if idempotencyKey.Valid {
		job.IdempotencyKey = idempotencyKey.String
	}

	// Insert execution attempt record (audit trail)
	txnID := uuid.New().String()
	attempt := job.Retries + 1
	if _, err = tx.Exec(
		`INSERT INTO job_transaction (id, job_id, worker_id, status, attempt, started_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		txnID, job.ID, workerID, string(StateInProgress), attempt, now,
	); err != nil {
		return nil, nil, err
	}

	if err = tx.Commit(); err != nil {
		return nil, nil, err
	}

	txn := &JobTransaction{
		ID:        txnID,
		JobID:     job.ID,
		WorkerID:  workerID,
		Status:    StateInProgress,
		Attempt:   attempt,
		StartedAt: now,
	}
	return &job, txn, nil
}

// MarkCompleted atomically marks a job and its transaction attempt as successful.
func (s *Store) MarkCompleted(jobID, txnID string) error {
	now := time.Now().UTC()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	if _, err = tx.Exec(
		`UPDATE jobs SET status = ?, updated_at = ? WHERE id = ?`,
		string(StateCompleted), now, jobID,
	); err != nil {
		return err
	}
	if _, err = tx.Exec(
		`UPDATE job_transaction SET status = ?, finished_at = ? WHERE id = ?`,
		string(StateCompleted), now, txnID,
	); err != nil {
		return err
	}
	return tx.Commit()
}

// MarkFailed records a failed attempt and either re-queues with exponential backoff
// or moves the job to the dead-letter queue when retries are exhausted.
func (s *Store) MarkFailed(job *Job, txnID, errMsg string) error {
	now := time.Now().UTC()
	newRetries := job.Retries + 1

	var nextStatus JobState
	var runAt time.Time

	if newRetries >= job.MaxRetries {
		nextStatus = StateDead
		runAt = now
	} else {
		nextStatus = StateQueued
		// Exponential backoff: attempt 1→5s, 2→10s, 3→20s, 4→40s, …
		// The next eligible run time is stored in jobs.run_at.
		backoffSecs := 5 * (1 << uint(newRetries-1))
		runAt = now.Add(time.Duration(backoffSecs) * time.Second)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	if _, err = tx.Exec(
		`UPDATE job_transaction SET status = ?, error_message = ?, finished_at = ? WHERE id = ?`,
		string(StateFailed), errMsg, now, txnID,
	); err != nil {
		return err
	}
	if _, err = tx.Exec(
		`UPDATE jobs
		 SET status = ?, updated_at = ?, run_at = ?, retries = ?, last_error = ?
		 WHERE id = ?`,
		string(nextStatus), now, runAt, newRetries, errMsg, job.ID,
	); err != nil {
		return err
	}
	return tx.Commit()
}

// GetJobs returns up to 200 jobs, optionally filtered by status and kind.
func (s *Store) GetJobs(status, kind string) ([]Job, error) {
	q := `SELECT id, type, kind, payload, status, COALESCE(idempotency_key,''),
	             created_at, updated_at, scheduled_at, run_at,
	             retries, max_retries, COALESCE(last_error,'')
	      FROM jobs`

	var args []any
	var where []string
	if status != "" {
		where = append(where, "status = ?")
		args = append(args, status)
	}
	if kind != "" {
		where = append(where, "kind = ?")
		args = append(args, kind)
	}
	for i, c := range where {
		if i == 0 {
			q += " WHERE " + c
		} else {
			q += " AND " + c
		}
	}
	q += " ORDER BY created_at DESC LIMIT 200"

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var jobs []Job
	for rows.Next() {
		var j Job
		if err := rows.Scan(
			&j.ID, &j.Type, &j.Kind, &j.Payload, &j.Status, &j.IdempotencyKey,
			&j.CreatedAt, &j.UpdatedAt,
			&j.ScheduledAt, &j.RunAt,
			&j.Retries, &j.MaxRetries, &j.LastError,
		); err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

// GetJobTransactions returns the full attempt history for one job, oldest first.
func (s *Store) GetJobTransactions(jobID string) ([]JobTransaction, error) {
	rows, err := s.db.Query(
		`SELECT id, job_id, worker_id, status, attempt,
		        started_at, finished_at, COALESCE(error_message,'')
		 FROM job_transaction WHERE job_id = ? ORDER BY attempt ASC`,
		jobID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var txns []JobTransaction
	for rows.Next() {
		var t JobTransaction
		if err := rows.Scan(
			&t.ID, &t.JobID, &t.WorkerID, &t.Status, &t.Attempt,
			&t.StartedAt, &t.FinishedAt, &t.ErrorMessage,
		); err != nil {
			return nil, err
		}
		txns = append(txns, t)
	}
	return txns, rows.Err()
}
