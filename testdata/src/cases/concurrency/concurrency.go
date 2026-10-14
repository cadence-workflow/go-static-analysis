// Package concurrency: native Go concurrency constructs (make/go/send/recv/range/
// close/select), each of which must use the workflow-safe equivalent.
package concurrency

import "go.uber.org/cadence/workflow"

func MyWorkflow(ctx workflow.Context) error {
	ch := make(chan int) // make
	go func() {}()       // go
	ch <- 1              // send
	v := <-ch            // recv
	_ = v
	for range ch { // range over channel
	}
	close(ch) // close
	select {   // select
	default:
	}
	return nil
}
