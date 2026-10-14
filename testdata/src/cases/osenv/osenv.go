// Package osenv: os environment/IO violations (a call and a var).
package osenv

import (
	"os"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	_ = os.Getenv("X") // call
	_ = os.Args        // package-level var
	return nil
}
