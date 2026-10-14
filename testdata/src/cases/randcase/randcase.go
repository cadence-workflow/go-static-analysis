// Package randcase: math/rand and crypto/rand violations.
package randcase

import (
	crand "crypto/rand"
	"math/rand"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	_ = rand.Intn(10) // math/rand
	buf := make([]byte, 4)
	_, _ = crand.Read(buf) // crypto/rand
	return nil
}
