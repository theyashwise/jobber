package workers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"jobber/internal/jobqueue"
)

// EmailPayload is the expected JSON payload for an "email:send" job.
//
// Example payload:
//
//	{"recipients":["alice@example.com","bob@example.com"],"subject":"Hello","body":"World"}
type EmailPayload struct {
	Recipients []string `json:"recipients"`
	Subject    string   `json:"subject"`
	Body       string   `json:"body"`
}

// RegisterEmailWorker registers the "email:send" processor on the worker pool.
//
// This is where you'd plug in a real SMTP client. For now it logs each recipient
// so you can verify the job actually executed with the correct payload.
func RegisterEmailWorker(pool *jobqueue.WorkerPool) {
	pool.RegisterProcessor("email:send", func(ctx context.Context, job *jobqueue.Job) error {
		var p EmailPayload
		if err := json.Unmarshal([]byte(job.Payload), &p); err != nil {
			return fmt.Errorf("email:send — invalid payload: %w", err)
		}
		if len(p.Recipients) == 0 {
			return fmt.Errorf("email:send — no recipients specified")
		}

		for _, r := range p.Recipients {
			// Respect context cancellation between sends
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
				log.Printf("[email:send] job=%s → sending to %s | subject: %q", job.ID, r, p.Subject)
			}
		}

		log.Printf("[email:send] job=%s → delivered to %d recipient(s): %s",
			job.ID, len(p.Recipients), strings.Join(p.Recipients, ", "))
		return nil
	})
}
