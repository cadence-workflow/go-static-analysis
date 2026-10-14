// Package ignorecase: the //nondet:ignore directive suppresses the finding on its
// line only; an un-annotated violation on the next line is still reported.
package ignorecase

import (
	"time"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	_ = time.Now() //nondet:ignore known-safe in this test
	_ = time.Now() // still reported
	return nil
}
