//go:build !windows

package util

// CPath returns the path as a C library can open it.
func CPath(path string) string { return path }
