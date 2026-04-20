package workers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"jobber/internal/jobqueue"
)

// ReportPayload is the expected JSON payload for a "report:generate" job.
//
// Example payload:
//
//	{"type": "sales", "from": "2024-01-01", "to": "2024-12-31"}
type ReportPayload struct {
	Type string `json:"type"` // "sales" | "inventory" | "users" …
	From string `json:"from"` // ISO date string
	To   string `json:"to"`   // ISO date string
}

// RegisterReportWorker registers the "report:generate" processor.
func RegisterReportWorker(pool *jobqueue.WorkerPool) {
	pool.RegisterProcessor("report:generate", func(ctx context.Context, job *jobqueue.Job) error {
		var p ReportPayload
		if err := json.Unmarshal([]byte(job.Payload), &p); err != nil {
			return fmt.Errorf("report:generate — invalid payload: %w", err)
		}
		if p.Type == "" {
			return fmt.Errorf("report:generate — report type is required")
		}

		log.Printf("[report:generate] job=%s → starting %s report (%s → %s)",
			job.ID, p.Type, p.From, p.To)

		// Simulate a report that takes up to 3 seconds and respects cancellation.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
		}

		log.Printf("[report:generate] job=%s → %s report complete", job.ID, p.Type)
		return nil
	})
}
