// Package helper is called across a package boundary by crosspkg.MyWorkflow.
package helper

import "go.uber.org/cadence/workflow"

// Do is a workflow helper reached from another package's workflow.
func Do(ctx workflow.Context) {
	_ = workflow.Now(ctx)
}
