// Package crosspkg: a workflow that reaches a helper in a DIFFERENT package.
// Both crosspkg.MyWorkflow and helper.Do must be detected as in-domain, which
// exercises cross-package reachability (whole-program load).
package crosspkg

import (
	"cases/crosspkg/helper"
	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) {
	helper.Do(ctx)
}
