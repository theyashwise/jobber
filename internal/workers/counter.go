package workers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"jobber/internal/counter"
	"jobber/internal/jobqueue"
)

// CounterPayload is the expected JSON payload for a "counter:increment" job.
//
// Example payload:
//
//	{"counter": "page_views", "by": 5}
//	{"counter": "signups",    "by": 1}
type CounterPayload struct {
	Counter string `json:"counter"` // name of the counter to increment
	By      int64  `json:"by"`      // amount to add; defaults to 1 if zero
}

// RegisterCounterWorker registers the "counter:increment" processor.
//
// The counter store is injected so this worker can write to the DB.
// Any number of counter names can be used — they are created on first use.
func RegisterCounterWorker(pool *jobqueue.WorkerPool, store *counter.Store) {
	pool.RegisterProcessor("counter:increment", func(ctx context.Context, job *jobqueue.Job) error {
		var p CounterPayload
		if err := json.Unmarshal([]byte(job.Payload), &p); err != nil {
			return fmt.Errorf("counter:increment — invalid payload: %w", err)
		}
		if p.Counter == "" {
			return fmt.Errorf("counter:increment — counter name is required")
		}
		by := p.By
		if by == 0 {
			by = 1
		}

		if err := store.Increment(p.Counter, by); err != nil {
			return fmt.Errorf("counter:increment — db error: %w", err)
		}

		log.Printf("[counter:increment] job=%s → %s += %d", job.ID, p.Counter, by)
		return nil
	})
}
