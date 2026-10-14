// Package falsepos guards against false positives: a method named Now on a user
// type, and a function taking the STANDARD library context.Context, must never
// be treated as workflow-related. This package has an empty workflow domain.
package falsepos

import (
	"context"
	"time"
)

type MyClock struct{}

// Now shares a name with workflow.Now but is an unrelated method on a user type.
func (MyClock) Now() time.Time { return time.Now() }

// NotAWorkflow takes the standard library context, not workflow.Context.
func NotAWorkflow(ctx context.Context) {}
