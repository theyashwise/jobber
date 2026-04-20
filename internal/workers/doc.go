// Package workers contains all concrete job processor implementations.
//
// How to add a new worker:
//  1. Create a new file, e.g. internal/workers/myworker.go
//  2. Define a typed payload struct (for safe JSON unmarshaling)
//  3. Write the handler: func RegisterMyWorker(pool *jobqueue.WorkerPool, ...) { ... }
//  4. Call RegisterMyWorker(...) from RegisterAll in registry.go
//
// That's it. The jobqueue.WorkerPool routes each job by type string to the
// matching handler function automatically.
package workers
