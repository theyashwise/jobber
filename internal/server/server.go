package server

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	_ "github.com/joho/godotenv/autoload"

	"jobber/internal/counter"
	"jobber/internal/database"
	"jobber/internal/jobqueue"
	"jobber/internal/workers"
)

// Server owns the HTTP server and all job queue components.
type Server struct {
	*http.Server

	port int
	db   database.Service

	jobStore    *jobqueue.Store
	jobWorker   *jobqueue.WorkerPool
	jobAPI      *jobqueue.API
	counterStore *counter.Store
	counterAPI  *counter.API
}

func NewServer() *Server {
	port, _ := strconv.Atoi(os.Getenv("PORT"))
	db := database.New()

	// WAL mode: allows concurrent reads alongside writes from 3 worker goroutines.
	// busy_timeout: if a write lock is held, wait up to 5s before returning SQLITE_BUSY.
	if _, err := db.DB().Exec(`PRAGMA journal_mode=WAL`); err != nil {
		log.Fatalf("WAL mode: %v", err)
	}
	if _, err := db.DB().Exec(`PRAGMA busy_timeout=5000`); err != nil {
		log.Fatalf("busy_timeout: %v", err)
	}

	jobStore, err := jobqueue.NewStore(db.DB())
	if err != nil {
		log.Fatalf("job store: %v", err)
	}
	// recoverStuckJobs is called inside NewStore — log the result here
	log.Printf("[startup] Job store ready. Any in_progress jobs from a previous run have been re-queued.")

	counterStore, err := counter.NewStore(db.DB())
	if err != nil {
		log.Fatalf("counter store: %v", err)
	}

	pool := jobqueue.NewWorkerPool(jobStore, 3)
	// Single call to wire all workers. To add a new worker type,
	// create a file in internal/workers/ and add it to RegisterAll.
	workers.RegisterAll(pool, counterStore)

	s := &Server{
		port:         port,
		db:           db,
		jobStore:     jobStore,
		jobWorker:    pool,
		jobAPI:       jobqueue.NewAPI(jobStore, pool),
		counterStore: counterStore,
		counterAPI:   counter.NewAPI(counterStore),
	}

	s.Server = &http.Server{
		Addr:         fmt.Sprintf(":%d", s.port),
		Handler:      s.RegisterRoutes(),
		IdleTimeout:  time.Minute,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	s.jobWorker.Start()
	return s
}

// ShutdownHook stops the worker pool cleanly before process exit.
func (s *Server) ShutdownHook() {
	if s.jobWorker != nil {
		s.jobWorker.Stop()
	}
}
