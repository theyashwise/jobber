package jobqueue

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
)

// API exposes the job queue and worker info over HTTP.
type API struct {
	store *Store
	pool  *WorkerPool
}

func NewAPI(store *Store, pool *WorkerPool) *API {
	return &API{store: store, pool: pool}
}

func (api *API) RegisterRoutes(e *echo.Echo) {
	g := e.Group("/api/jobs")
	g.POST("", api.EnqueueJob)
	g.GET("", api.ListJobs)
	g.GET("/:id/transactions", api.ListJobTransactions)

	e.GET("/api/workers", api.ListWorkers)
}

// EnqueueRequest is the body for POST /api/jobs.
// scheduled_at is optional — omit for immediate async execution.
// idempotency_key is optional — if provided, duplicate requests with the same key
// return the existing job instead of creating a new one.
type EnqueueRequest struct {
	Type           string     `json:"type"`
	Kind           JobKind    `json:"kind"`            // "async" | "scheduled"; inferred from scheduled_at
	Payload        string     `json:"payload"`
	MaxRetries     int        `json:"max_retries"`     // default 3
	ScheduledAt    *time.Time `json:"scheduled_at"`    // RFC3339; nil = run immediately
	IdempotencyKey string     `json:"idempotency_key"` // optional dedup key
}

// EnqueueJob handles POST /api/jobs
func (api *API) EnqueueJob(c echo.Context) error {
	var req EnqueueRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request payload"})
	}
	if req.Type == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "type is required"})
	}

	job, err := api.store.Enqueue(EnqueueParams{
		Type:           req.Type,
		Kind:           req.Kind,
		Payload:        req.Payload,
		MaxRetries:     req.MaxRetries,
		ScheduledAt:    req.ScheduledAt,
		IdempotencyKey: req.IdempotencyKey,
	})
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusCreated, job)
}

// ListJobs handles GET /api/jobs?status=<state>&kind=<async|scheduled>
func (api *API) ListJobs(c echo.Context) error {
	jobs, err := api.store.GetJobs(c.QueryParam("status"), c.QueryParam("kind"))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	if jobs == nil {
		jobs = []Job{}
	}
	return c.JSON(http.StatusOK, jobs)
}

// ListJobTransactions handles GET /api/jobs/:id/transactions
func (api *API) ListJobTransactions(c echo.Context) error {
	txns, err := api.store.GetJobTransactions(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	if txns == nil {
		txns = []JobTransaction{}
	}
	return c.JSON(http.StatusOK, txns)
}

// ListWorkers handles GET /api/workers
func (api *API) ListWorkers(c echo.Context) error {
	return c.JSON(http.StatusOK, api.pool.RegisteredTypes())
}
