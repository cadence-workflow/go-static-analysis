// Package cadence is a minimal hermetic stub of the root go.uber.org/cadence
// package for the go-nondet corpus (and the cloud-migrator impact experiment).
// It is NOT the real Cadence SDK: it exposes only the identifiers real workflow
// code references, so those packages type-check under GOPATH mode. The analyzer
// keys on the workflow/worker sub-packages, not on this one; it exists purely so
// files importing the root package resolve rather than degrading the load.
package cadence

// CustomError is the workflow/activity error carrying a caller-defined reason.
type CustomError struct{ reason string }

// Error implements the error interface.
func (e *CustomError) Error() string { return e.reason }

// NewCustomError constructs a CustomError with the given reason and details.
func NewCustomError(reason string, details ...interface{}) *CustomError {
	return &CustomError{reason: reason}
}

// NewCanceledError constructs the error signalling a canceled workflow/activity.
func NewCanceledError(details ...interface{}) *CustomError {
	return &CustomError{reason: "canceled"}
}
