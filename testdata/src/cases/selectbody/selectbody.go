// Package selectbody checks that native concurrency inside a select case body is
// still reported. Only the comm op in the case header is part of the select and
// must not be double-reported.
package selectbody

import "go.uber.org/cadence/workflow"

// MyWorkflow has a select whose case body spawns a goroutine.
func MyWorkflow(ctx workflow.Context) error {
	ch := make(chan int) // make
	select {              // select
	case v := <-ch: // recv in the case header: part of the select, not re-reported
		go func() { _ = v }() // go in the body: reported
	}
	return nil
}
