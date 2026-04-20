package jobqueue

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

// Processor is the function signature every job handler must implement.
// The context carries a per-job timeout; the handler should respect cancellation.
type Processor func(ctx context.Context, job *Job) error

// WorkerPool manages a fixed pool of goroutines that poll for and execute jobs.
// It is safe for concurrent use.
type WorkerPool struct {
	store        *Store
	numWorkers   int
	processors   map[string]Processor
	processorsMu sync.RWMutex
	wg           sync.WaitGroup
	quit         chan struct{}
}

func NewWorkerPool(store *Store, numWorkers int) *WorkerPool {
	return &WorkerPool{
		store:      store,
		numWorkers: numWorkers,
		processors: make(map[string]Processor),
		quit:       make(chan struct{}),
	}
}

// RegisterProcessor registers a handler function for a given job type.
//
// The mapping is simple: job.Type ("email:send", "counter:increment", …)
// is the key used to look up the processor at execution time.
// Any job whose type has no registered processor is immediately failed.
func (p *WorkerPool) RegisterProcessor(jobType string, proc Processor) {
	p.processorsMu.Lock()
	defer p.processorsMu.Unlock()
	p.processors[jobType] = proc
}

// RegisteredTypes returns the sorted list of job types that have a registered handler.
// Used by the API to expose which job types the server can currently process.
func (p *WorkerPool) RegisteredTypes() []string {
	p.processorsMu.RLock()
	defer p.processorsMu.RUnlock()
	types := make([]string, 0, len(p.processors))
	for t := range p.processors {
		types = append(types, t)
	}
	return types
}

// Start launches numWorkers goroutines, each polling independently.
func (p *WorkerPool) Start() {
	for i := 0; i < p.numWorkers; i++ {
		p.wg.Add(1)
		go p.workerLoop(i)
	}
	log.Printf("[WorkerPool] Started %d workers\n", p.numWorkers)
}

// Stop signals all workers to finish their current job then exit.
// It blocks until all workers have shut down cleanly.
func (p *WorkerPool) Stop() {
	close(p.quit)
	p.wg.Wait()
	log.Println("[WorkerPool] All workers stopped")
}

// workerLoop is the main loop for a single worker goroutine.
func (p *WorkerPool) workerLoop(id int) {
	defer p.wg.Done()

	workerID := fmt.Sprintf("worker-%d", id)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	log.Printf("[%s] Ready\n", workerID)

	for {
		select {
		case <-p.quit:
			log.Printf("[%s] Shutting down\n", workerID)
			return
		case <-ticker.C:
			job, txn, err := p.store.Dequeue(workerID)
			if err != nil {
				log.Printf("[%s] Dequeue error: %v\n", workerID, err)
				continue
			}
			if job == nil {
				continue // queue empty, keep polling
			}

			log.Printf("[%s] Picked up job=%s type=%s attempt=%d\n", workerID, job.ID, job.Type, txn.Attempt)
			p.processJob(workerID, job, txn)
		}
	}
}

// processJob executes one job and updates its status based on the result.
func (p *WorkerPool) processJob(workerID string, job *Job, txn *JobTransaction) {
	p.processorsMu.RLock()
	proc, exists := p.processors[job.Type]
	p.processorsMu.RUnlock()

	if !exists {
		errMsg := fmt.Sprintf("no processor registered for job type %q", job.Type)
		log.Printf("[%s] %s\n", workerID, errMsg)
		_ = p.store.MarkFailed(job, txn.ID, errMsg)
		return
	}

	// Give each job up to 5 minutes; the processor should respect ctx.Done().
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if err := proc(ctx, job); err != nil {
		log.Printf("[%s] Job %s failed (attempt %d): %v\n", workerID, job.ID, txn.Attempt, err)
		_ = p.store.MarkFailed(job, txn.ID, err.Error())
	} else {
		log.Printf("[%s] Job %s completed (attempt %d)\n", workerID, job.ID, txn.Attempt)
		_ = p.store.MarkCompleted(job.ID, txn.ID)
	}
}
