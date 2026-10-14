// Package plain is a dependency-free fixture: it imports nothing external, so
// the loader test can confirm full type information is produced for a package
// with no third-party (Cadence) dependency.
package plain

// Add returns the sum of a and b.
func Add(a, b int) int { return a + b }
