// Package randv2 covers math/rand/v2 and time.AfterFunc on the replay path, both
// of which the forbidden-call table historically missed.
package randv2

import (
	randv2 "math/rand/v2"
	"time"

	"go.uber.org/cadence/workflow"
)

// MyWorkflow reads v2 randomness and schedules a wall-clock timer callback.
func MyWorkflow(ctx workflow.Context) error {
	_ = randv2.IntN(10)                    // math/rand/v2
	time.AfterFunc(time.Second, func() {}) // time.AfterFunc
	return nil
}
