//go:build !linux

package upgrade

// Only Linux SSH-managed directories can satisfy the worker precondition.
func privateRoot(string) bool       { return false }
func trustedDirectory(string) bool  { return false }
func trustedFile(string, bool) bool { return false }
