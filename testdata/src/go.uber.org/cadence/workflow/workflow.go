// Package workflow is a minimal hermetic stub of go.uber.org/cadence/workflow
// for the go-nondet corpus tests. It is NOT the real Cadence SDK: it exposes
// only the identifiers the testdata fixtures reference, with signatures close
// enough for the fixtures to type-check under GOPATH mode.
//
// The analyzer identifies Cadence constructs purely by package import path
// (this package's path is "go.uber.org/cadence/workflow") plus symbol name, so
// a stub at this path is indistinguishable from the real SDK for its purposes.
package workflow

import "time"

// Context is the workflow context. The analyzer's seed detection keys on the
// type identity (path "go.uber.org/cadence/workflow", name "Context"), so a
// plain named interface here is sufficient.
type Context interface{}

// Version identifies a code revision behind a GetVersion gate.
type Version int

// DefaultVersion is the version returned before a change is introduced.
const DefaultVersion Version = -1

// RegisterOptions configures RegisterWithOptions/RegisterWorkflowWithOptions.
type RegisterOptions struct{ Name string }

// Future is returned by the activity/child-workflow/timer scheduling calls.
type Future interface {
	Get(ctx Context, valuePtr interface{}) error
	IsReady() bool
}

// ChildWorkflowFuture is the Future returned by ExecuteChildWorkflow.
type ChildWorkflowFuture interface {
	Future
	GetChildWorkflowExecution() Future
}

// Value is returned by SideEffect.
type Value interface{}

// Channel is the workflow-safe channel (signal channels and NewChannel).
type Channel interface {
	Receive(ctx Context, valuePtr interface{}) (more bool)
	ReceiveAsync(valuePtr interface{}) (ok bool)
	Send(ctx Context, v interface{})
	SendAsync(v interface{}) (ok bool)
	Close()
}

// Selector is the workflow-safe select. Its AddReceive/AddFuture callbacks are
// func literals, which is why the skeleton extractor must descend into closures.
type Selector interface {
	AddReceive(c Channel, f func(c Channel, more bool)) Selector
	AddFuture(future Future, f func(f Future)) Selector
	AddDefault(f func())
	Select(ctx Context)
	HasPending() bool
}

// CancelFunc cancels a context returned by WithCancel.
type CancelFunc func()

// Now returns the workflow's deterministic clock reading.
func Now(ctx Context) time.Time { return time.Time{} }

// Sleep durably blocks the workflow for d.
func Sleep(ctx Context, d time.Duration) error { return nil }

// NewTimer starts a durable timer.
func NewTimer(ctx Context, d time.Duration) Future { return nil }

// GetVersion introduces or reads a version gate for changeID.
func GetVersion(ctx Context, changeID string, minSupported, maxSupported Version) Version {
	return DefaultVersion
}

// ExecuteActivity schedules an activity.
func ExecuteActivity(ctx Context, activity interface{}, args ...interface{}) Future { return nil }

// ExecuteLocalActivity schedules a local activity.
func ExecuteLocalActivity(ctx Context, activity interface{}, args ...interface{}) Future {
	return nil
}

// ExecuteChildWorkflow schedules a child workflow.
func ExecuteChildWorkflow(ctx Context, childWorkflow interface{}, args ...interface{}) ChildWorkflowFuture {
	return nil
}

// NewSelector creates a workflow-safe selector.
func NewSelector(ctx Context) Selector { return nil }

// NewChannel creates an unbuffered workflow-safe channel.
func NewChannel(ctx Context) Channel { return nil }

// NewBufferedChannel creates a buffered workflow-safe channel.
func NewBufferedChannel(ctx Context, size int) Channel { return nil }

// GetSignalChannel returns the channel signalName is delivered on.
func GetSignalChannel(ctx Context, signalName string) Channel { return nil }

// Go spawns a workflow-safe coroutine running f.
func Go(ctx Context, f func(ctx Context)) {}

// GoNamed spawns a named workflow-safe coroutine running f.
func GoNamed(ctx Context, name string, f func(ctx Context)) {}

// WithActivityOptions returns a context carrying activity options.
func WithActivityOptions(ctx Context, options interface{}) Context { return ctx }

// WithChildOptions returns a context carrying child-workflow options.
func WithChildOptions(ctx Context, options interface{}) Context { return ctx }

// WithCancel returns a cancellable child context.
func WithCancel(ctx Context) (Context, CancelFunc) { return ctx, func() {} }

// SideEffect records the result of f in workflow history (the determinism
// escape hatch).
func SideEffect(ctx Context, f func(ctx Context) interface{}) Value { return nil }

// MutableSideEffect records the result of f under the marker id, re-recording
// only when equals reports the value changed.
func MutableSideEffect(ctx Context, id string, f func(ctx Context) interface{}, equals func(a, b interface{}) bool) Value {
	return nil
}

// SignalExternalWorkflow sends signalName to another workflow execution.
func SignalExternalWorkflow(ctx Context, workflowID, runID, signalName string, arg interface{}) Future {
	return nil
}

// RequestCancelExternalWorkflow requests cancellation of another workflow execution.
func RequestCancelExternalWorkflow(ctx Context, workflowID, runID string) Future { return nil }

// Register registers a workflow function (deprecated package-level form).
func Register(w interface{}) {}

// RegisterWithOptions registers a workflow function with options.
func RegisterWithOptions(w interface{}, options RegisterOptions) {}
