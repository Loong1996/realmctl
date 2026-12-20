//go:build !linux

package upgrade

// Only Linux SSH-managed directories can satisfy the worker precondition.
func privateRoot(string) bool { return false }
