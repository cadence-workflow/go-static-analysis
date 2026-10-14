// Package goclosure: a goroutine wrapping a non-deterministic call. Both the
// native `go` (concurrency) and the time.Now inside the inline closure (time)
// must be reported — the closure body is inspected lexically, with no double count.
package goclosure

import (
	"time"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	go func() {
		_ = time.Now()
	}()
	return nil
}
