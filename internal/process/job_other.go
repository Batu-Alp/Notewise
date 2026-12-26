//go:build !windows

package process

// StopChildrenOnExit is only needed and implemented on Windows.
func StopChildrenOnExit() error { return nil }
