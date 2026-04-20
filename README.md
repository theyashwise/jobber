# Jobber — Background Job Queue System

A minimal, production-quality background job processing system built with **Go** (backend) and **React** (frontend), backed by **SQLite**. Inspired by systems like Sidekiq and Resque.

---

## ⚡ Quick Start

The fastest way to run the whole stack is via Docker:

```bash
docker-compose up --build
```

| Service | URL |
|---|---|
| **Frontend** | http://localhost:5173 |
| **Backend API** | http://localhost:8080 |

### Native (Development)

**Backend**
```bash
go mod download
go run ./cmd/api
```

**Frontend** (in a second terminal)
```bash
cd frontend
npm install
npm run dev
```

---

## 🏗️ Project Structure

```
jobber/
├── cmd/api/
│   └── main.go                  # Entry point, graceful shutdown
│
├── internal/
│   ├── database/
│   │   └── database.go          # SQLite connection, WAL mode
│   │
│   ├── jobqueue/                # Core job queue engine
│   │   ├── models.go            # Job, JobTransaction structs & state enums
│   │   ├── store.go             # All DB operations (enqueue, dequeue, fail, complete)
│   │   ├── worker.go            # WorkerPool: goroutines, polling, job dispatch
│   │   └── handler.go           # HTTP handlers for /api/jobs
│   │
│   ├── workers/                 # Concrete job processor implementations
│   │   ├── doc.go               # How-to-add-a-worker guide
│   │   ├── registry.go          # RegisterAll(pool, counterStore) — single wiring point
│   │   ├── email.go             # "email:send" processor
│   │   ├── counter.go           # "counter:increment" processor
│   │   └── report.go            # "report:generate" processor
│   │
│   ├── counter/
│   │   ├── store.go             # SQLite-backed counter (real persistence)
│   │   └── handler.go           # GET /api/counters
│   │
│   └── server/
│       ├── server.go            # HTTP server init, WAL/timeout setup
│       └── routes.go            # Route registration
│
├── frontend/src/
│   ├── App.tsx                  # Dashboard UI
│   └── index.css                # Design system / styles
│
├── Dockerfile
└── docker-compose.yml
```

---

## 🗄️ Database Schema

### `jobs` — Master job record

| Column | Type | Description |
|---|---|---|
| `id` | TEXT PK | UUID generated on enqueue |
| `type` | TEXT | Processor name, e.g. `email:send` |
| `kind` | TEXT | `async` (run now) or `scheduled` (run at future time) |
| `payload` | TEXT | JSON string; processor-specific |
| `status` | TEXT | `queued → in_progress → completed / dead` |
| `idempotency_key` | TEXT UNIQUE | Optional. Duplicate requests with same key return original job |
| `created_at` | DATETIME | When the job was enqueued |
| `updated_at` | DATETIME | Last status change |
| `scheduled_at` | DATETIME | User-requested execution time. `= created_at` for async jobs |
| `run_at` | DATETIME | Actual next eligible time. Shifts forward on each backoff retry |
| `retries` | INTEGER | Aggregate attempt count (monotonically increasing) |
| `max_retries` | INTEGER | Retry budget. Default: 3 |
| `last_error` | TEXT | Denormalized copy of the most recent failure message (for fast UI display without joining `job_transaction`) |

### `job_transaction` — Per-attempt audit trail

One row is written every time a worker picks up a job. This gives a complete history of which worker ran each attempt, when it started, when it finished, and what error it returned.

| Column | Type | Description |
|---|---|---|
| `id` | TEXT PK | UUID |
| `job_id` | TEXT FK | References `jobs(id)` |
| `worker_id` | TEXT | e.g. `worker-0`, `worker-2` |
| `status` | TEXT | `in_progress → completed / failed` |
| `attempt` | INTEGER | Attempt number (1 = first, 2 = first retry, …) |
| `started_at` | DATETIME | When the worker picked up this job |
| `finished_at` | DATETIME | Set on complete or failure. NULL means still running |
| `retry_after` | DATETIME | When the next attempt will fire (NULL if completed or dead) |
| `error_message` | TEXT | Error returned by the processor |

### `counters` — Demo: real persistent state

| Column | Type | Description |
|---|---|---|
| `name` | TEXT PK | Counter name, e.g. `page_views` |
| `value` | INTEGER | Current count |
| `updated_at` | DATETIME | Last increment |

---

## 🌐 API Reference

### Enqueue a job

```
POST /api/jobs
Content-Type: application/json
```

**Request body:**

| Field | Type | Required | Description |
|---|---|---|---|
| `type` | string | ✅ | Must match a registered processor |
| `payload` | string | ✅ | JSON string passed to the processor |
| `kind` | string | | `"async"` (default) or `"scheduled"` |
| `scheduled_at` | RFC3339 | | Future time; auto-sets `kind=scheduled` |
| `max_retries` | int | | Default 3 |
| `idempotency_key` | string | | If set, duplicate requests return the original job |

**Examples:**

```bash
# Async job
curl -X POST http://localhost:8080/api/jobs \
  -H 'Content-Type: application/json' \
  -d '{"type":"email:send","payload":"{\"recipients\":[\"alice@example.com\"],\"subject\":\"Hi\"}"}'

# Scheduled job
curl -X POST http://localhost:8080/api/jobs \
  -H 'Content-Type: application/json' \
  -d '{"type":"report:generate","payload":"{\"type\":\"sales\"}","scheduled_at":"2026-04-21T09:00:00Z"}'

# Counter increment (verifiable side-effect)
curl -X POST http://localhost:8080/api/jobs \
  -H 'Content-Type: application/json' \
  -d '{"type":"counter:increment","payload":"{\"counter\":\"page_views\",\"by\":5}"}'

# Idempotent enqueue — second request returns same job
curl -X POST http://localhost:8080/api/jobs \
  -H 'Content-Type: application/json' \
  -d '{"type":"email:send","payload":"{}","idempotency_key":"welcome-email-user-42"}'
```

### List jobs

```
GET /api/jobs                      # all jobs
GET /api/jobs?status=dead          # dead-letter queue
GET /api/jobs?status=queued&kind=scheduled  # pending scheduled jobs
```

### Execution audit trail

```
GET /api/jobs/:id/transactions
```

Returns every attempt for a given job — worker ID, start/finish time, error, retry schedule.

### Counters (live state)

```
GET /api/counters
```

---

## 🔌 How to Write a New Worker

The worker system is designed for easy extension. Here's a real example — a worker that sends a Slack notification:

**1. Create `internal/workers/slack.go`**

```go
package workers

import (
    "context"
    "encoding/json"
    "fmt"
    "log"
    "jobber/internal/jobqueue"
)

// SlackPayload defines the expected JSON for a "slack:notify" job.
type SlackPayload struct {
    Channel string `json:"channel"`
    Message string `json:"message"`
}

func RegisterSlackWorker(pool *jobqueue.WorkerPool) {
    pool.RegisterProcessor("slack:notify", func(ctx context.Context, job *jobqueue.Job) error {
        var p SlackPayload
        if err := json.Unmarshal([]byte(job.Payload), &p); err != nil {
            return fmt.Errorf("slack:notify — invalid payload: %w", err)
        }
        // Plug in your real Slack client here
        log.Printf("[slack:notify] → #%s: %s", p.Channel, p.Message)
        return nil
    })
}
```

**2. Add it to `internal/workers/registry.go`**

```go
func RegisterAll(pool *jobqueue.WorkerPool, counterStore *counter.Store) {
    RegisterEmailWorker(pool)
    RegisterCounterWorker(pool, counterStore)
    RegisterReportWorker(pool)
    RegisterSlackWorker(pool)  // ← add this line
}
```

**3. Enqueue it**

```bash
curl -X POST http://localhost:8080/api/jobs \
  -d '{"type":"slack:notify","payload":"{\"channel\":\"alerts\",\"message\":\"Deploy complete\"}"}'
```

That's the entire workflow. No framework changes, no registration config, no code generation.

---

## ✅ System Guarantees

| Property | Guarantee | Detail |
|---|---|---|
| **Duplicate processing** | Prevented | `sync.Mutex` on dequeue ensures only one goroutine enters the SELECT+UPDATE block at a time within a process |
| **Crash tolerance** | ✅ At restart | On startup, all `in_progress` jobs are re-queued automatically (`recoverStuckJobs`) |
| **Delivery semantics** | At-least-once | A job that was mid-execution when a crash happened will run again. Processors should be idempotent |
| **Idempotent enqueue** | Optional | Supply `idempotency_key` to prevent double-enqueueing the same logical job |
| **Retry + backoff** | Exponential | `5s → 10s → 20s → 40s …` between attempts. Configurable `max_retries` per job |
| **Dead-letter queue** | ✅ | Jobs exceeding `max_retries` move to `status=dead`. Queryable via `?status=dead` |
| **Scheduled execution** | ✅ One-time | Schedule a job to run no earlier than `scheduled_at`. Workers gate on `run_at <= now` |
| **Concurrency** | 3 workers | Configurable in `server.go`. Workers run as goroutines, share one SQLite connection pool |

---

## 📦 Dependencies

| Package | Purpose |
|---|---|
| `github.com/labstack/echo/v4` | HTTP router |
| `github.com/mattn/go-sqlite3` | CGO SQLite bindings |
| `github.com/google/uuid` | UUID generation for job/transaction IDs |
| `github.com/joho/godotenv` | `.env` file loading |
| `react` + `vite` | Frontend framework and build tool |
| `lucide-react` | Icon library |
| `date-fns` | Timestamp formatting |
