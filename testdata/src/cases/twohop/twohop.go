// Package twohop exercises interprocedural detection two calls deep: the forbidden
// time.Now lives in level2, reachable only via MyWorkflow -> level1 -> level2.
// The finding's call chain must reconstruct that full path.
package twohop

import (
	"time"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	level1()
	return nil
}

func level1() { level2() }

func level2() { _ = time.Now() }
