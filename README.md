# Jobber — Production-Ready Background Job Queue

![Jobber Banner](banner.png)

Jobber is a high-performance, minimal background job processing system built with **Go** and **React**, backed by **SQLite**. It provides a robust alternative to Redis-based systems like Sidekiq or BullMQ for applications that prefer the simplicity and reliability of a SQL-based queue with zero external dependencies.

---

## ⚡ Quick Start

### 🐳 Using Docker (Recommended)
The fastest way to get started with the full stack:

```bash
docker-compose up --build
```
- **Dashboard**: [http://localhost:5173](http://localhost:5173)
- **API Endpoint**: [http://localhost:8080](http://localhost:8080)

### 🛠️ Local Development

**Backend (Go)**
```bash
go run ./cmd/api
```

**Frontend (React)**
```bash
cd frontend
npm install
npm run dev
```

---

## ✨ Features

- 🚀 **Asynchronous Execution**: Offload heavy tasks to background workers effortlessly.
- 📅 **Scheduled Jobs**: Run tasks at any specific time in the future.
- 🔁 **Exponential Backoff**: Automatic retries with increasing delays (`5s`, `10s`, `20s`...).
- 🛡️ **Idempotency Support**: Optional idempotency keys to prevent duplicate job processing.
- 📊 **Real-time Dashboard**: Monitor jobs, view audit trails, and track live stats in a sleek React UI.
- 💀 **Dead Letter Queue**: Automatically captures jobs that fail after maximum retries.
- 📦 **Zero-Config Persistence**: Built on SQLite with WAL mode for high concurrency and crash tolerance.
- 🔌 **Extensible Architecture**: Add new job processors in seconds with a simple registry pattern.

---

## 🏗️ System Architecture

Jobber uses a "Poll & Lease" model ensuring at-least-once delivery semantics.

```mermaid
graph TD
    User([User]) -->|HTTP POST| API[Go API /cmd/api]
    Dashboard[React Dashboard] -->|HTTP GET/POST| API
    
    subgraph "Core System"
        API -->|Enqueue/Query| Store[(SQLite Database)]
        WP[Worker Pool] -->|Poll/Lease| Store
        WP -->|Dispatch| Workers{Job Processors}
    end

    subgraph "Processors"
        Workers -->|email:send| P1[Email Worker]
        Workers -->|counter:inc| P2[Counter Worker]
        Workers -->|report:gen| P3[Report Worker]
    end

    P1 & P2 & P3 -->|Success/Fail| Store
```

---

## 🌐 API Reference

### Enqueue a New Job
`POST /api/jobs`

| Field | Type | Description |
|---|---|---|
| `type` | `string` | **Required**. e.g., `email:send` |
| `payload` | `string` | **Required**. JSON encoded data for the worker |
| `kind` | `string` | `"async"` or `"scheduled"` |
| `scheduled_at` | `RFC3339` | Future time for scheduled execution |
| `max_retries` | `int` | Override default retry limit (3) |
| `idempotency_key` | `string` | Optional unique key for deduplication |

**Example:**
```bash
curl -X POST http://localhost:8080/api/jobs \
  -H 'Content-Type: application/json' \
  -d '{
    "type": "email:send",
    "payload": "{\"to\": \"user@example.com\"}",
    "idempotency_key": "user-signup-123"
  }'
```

---

## 🔌 Writing Custom Workers

Jobber is designed for simplicity. Adding a worker is a 2-step process:

1. **Define the Logic**: Create a function that matches the `Processor` signature.
2. **Register**: Add it to the worker pool in `internal/workers/registry.go`.

```go
// Example slack worker
pool.RegisterProcessor("slack:notify", func(ctx context.Context, job *jobqueue.Job) error {
    // 1. Unmarshal job.Payload
    // 2. Perform work
    return nil // or return error for retry
})
```

---

## ✅ Guarantees & Implementation

| Guarantee | Mechanism |
|---|---|
| **Crash Tolerance** | `recoverStuckJobs` on startup resets `in_progress` jobs. |
| **Concurrency** | SQLite WAL mode + Row-level locking logic via state transactions. |
| **Delivery** | At-least-once delivery. Processors are expected to be idempotent. |
| **Retries** | Exponential backoff: `5 * (2^(attempt-1))` seconds. |
| **Observability** | Full execution audit trail stored in `job_transaction` table. |

---

## 🛠️ Project Structure

- `cmd/api/`: Application entry point and server initialization.
- `internal/jobqueue/`: Core engine logic (Store, Worker Pool, Scheduler).
- `internal/workers/`: Concrete job processor implementations.
- `internal/server/`: HTTP routing and middleware setup.
- `frontend/`: Vite + React + Lucide dashboard.

---

## 📄 License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

