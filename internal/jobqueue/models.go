package jobqueue

import "time"

type JobState string

const (
	StateQueued     JobState = "queued"
	StateInProgress JobState = "in_progress"
	StateCompleted  JobState = "completed"
	StateFailed     JobState = "failed"
	StateDead       JobState = "dead"
)

type JobKind string

const (
	// KindAsync: run as soon as a worker is free.
	KindAsync JobKind = "async"
	// KindScheduled: run no earlier than scheduled_at.
	KindScheduled JobKind = "scheduled"
)

// Job is the master record for a unit of work.
//
// Design decisions:
//   - kind + scheduled_at control WHEN the job is eligible.
//     For async jobs scheduled_at = created_at; run_at starts equal to
//     scheduled_at and shifts forward on each backoff retry.
//   - last_error is a denormalized copy of the most recent failure message.
//     This is intentional: it lets the UI display an error without joining
//     job_transaction on every list render.
//   - retries is the aggregate count, monotonically increasing.
type Job struct {
	ID             string    `json:"id"`
	Type           string    `json:"type"`
	Kind           JobKind   `json:"kind"`
	Payload        string    `json:"payload"`
	Status         JobState  `json:"status"`
	IdempotencyKey string    `json:"idempotency_key,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	ScheduledAt    time.Time `json:"scheduled_at"`
	RunAt          time.Time `json:"run_at"`
	Retries        int       `json:"retries"`
	MaxRetries     int       `json:"max_retries"`
	LastError      string    `json:"last_error,omitempty"`
}

// JobTransaction is an immutable audit record of one execution attempt.
//
// One row per attempt:
//   - attempt:      which try this was (1 = first, 2 = first retry, …)
//   - started_at:   when the worker claimed the job
//   - finished_at:  when it completed or failed (nil while running)
//   - error_message: what went wrong (empty on success)
//
// Note: the next retry time is on jobs.run_at, not duplicated here.
type JobTransaction struct {
	ID           string     `json:"id"`
	JobID        string     `json:"job_id"`
	WorkerID     string     `json:"worker_id"`
	Status       JobState   `json:"status"`
	Attempt      int        `json:"attempt"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	ErrorMessage string     `json:"error_message,omitempty"`
}
