package util

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// CPath returns the path as a C library can open it. Those take the bytes for
// characters of the system's code page, so they do not find a file in
// C:\Users\José. The path from the current folder, or else its short name,
// usually has nothing but ASCII in it.
func CPath(path string) string {
	if path == "" || ascii(path) {
		return path
	}
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(wd, path); err == nil && ascii(rel) {
			return rel
		}
	}
	if long, err := windows.UTF16PtrFromString(path); err == nil {
		buf := make([]uint16, 1024)
		if n, err := windows.GetShortPathName(long, &buf[0], uint32(len(buf))); err == nil && int(n) < len(buf) {
			if short := windows.UTF16ToString(buf[:n]); ascii(short) {
				return short
			}
		}
	}
	return path
}

func ascii(s string) bool { return strings.IndexFunc(s, func(r rune) bool { return r > 126 }) < 0 }
