// Package safe collects the tricky NON-violations that must stay silent:
//   - the workflow.* deterministic replacements,
//   - a method named Now on a user type (not time.Now),
//   - a non-deterministic call inside an activity body (runs elsewhere).
package safe

import (
	"context"
	"time"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	_ = workflow.Now(ctx)               // safe replacement
	_ = workflow.Sleep(ctx, time.Second) // safe replacement (time.Second is a const)
	var c Clock
	_ = c.Now()                          // method named Now on a user type
	workflow.ExecuteActivity(ctx, MyActivity)
	return nil
}

// Clock has a Now method that must NOT be confused with time.Now.
type Clock struct{}

func (Clock) Now() int { return 0 }

// MyActivity runs outside the workflow domain; time.Now here is legitimate.
func MyActivity(ctx context.Context) error {
	_ = time.Now()
	return nil
}
