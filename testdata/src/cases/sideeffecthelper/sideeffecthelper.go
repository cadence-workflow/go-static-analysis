// Package sideeffecthelper exercises a helper invoked only from inside a
// SideEffect func literal (spec §5). The literal runs outside the replay path,
// so the helper it calls must stay out of the workflow domain and its
// non-deterministic calls must not be flagged.
package sideeffecthelper

import (
	"time"

	"go.uber.org/cadence/workflow"
)

// MyWorkflow delegates to newID from inside the SideEffect literal, which is the
// common escape-hatch pattern.
func MyWorkflow(ctx workflow.Context) error {
	_ = workflow.SideEffect(ctx, func(ctx workflow.Context) interface{} {
		return newID()
	})
	return nil
}

// newID is reached only from within the SideEffect literal above, so it is not on
// the replay path. Its time.Now must not pull it into the workflow domain.
func newID() string {
	return time.Now().Format(time.RFC3339)
}
