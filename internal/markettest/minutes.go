// Package markettest provides test isolation across packages that share market rules.
package markettest

// SnapshotMinutes returns a cleanup function for non-parallel tests.
// The market package installs the hook so no public reset operation is needed.
var SnapshotMinutes func() func()
