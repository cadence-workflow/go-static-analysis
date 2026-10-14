// Package timecase: direct + one-hop time.* violations.
package timecase

import (
	"time"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	_ = time.Now() // direct
	helper()
	return nil
}

func helper() { time.Sleep(time.Second) } // one-hop
