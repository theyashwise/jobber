package workers

import (
	"jobber/internal/counter"
	"jobber/internal/jobqueue"
)

// RegisterAll wires every worker to the pool.
//
// To add a new worker type:
//  1. Create a new file in this package (e.g. myworker.go)
//  2. Define your typed payload struct
//  3. Write RegisterMyWorker(pool, ...) func
//  4. Call it here
func RegisterAll(pool *jobqueue.WorkerPool, counterStore *counter.Store) {
	RegisterEmailWorker(pool)
	RegisterCounterWorker(pool, counterStore)
	RegisterReportWorker(pool)
}
