// Package worker is a minimal hermetic stub of go.uber.org/cadence/worker for
// the go-nondet corpus tests. See the sibling workflow package for why a stub
// at this import path is sufficient: the analyzer matches registration calls by
// package path ("go.uber.org/cadence/worker") plus method name.
package worker

import (
	"time"

	"go.uber.org/cadence/workflow"
)

// Worker registers workflows and activities with the Cadence service.
type Worker interface {
	RegisterWorkflow(w interface{})
	RegisterWorkflowWithOptions(w interface{}, options workflow.RegisterOptions)
}

// Options configures a Worker. Only the fields real code sets need to exist for
// the stub to type-check; the analyzer never inspects them.
type Options struct {
	MaxConcurrentActivityExecutionSize int
	WorkerActivitiesPerSecond          float64
	EnableLoggingInReplay              bool
	DisableWorkflowWorker              bool
	DisableActivityWorker              bool
	StickyScheduleToStartTimeout       time.Duration
}
