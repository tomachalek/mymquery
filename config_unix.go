//go:build unix

package main

import (
	"os"
	"syscall"
)

// fileOwner returns the uid of a file's owner
func fileOwner(st os.FileInfo) (int, bool) {
	if s, ok := st.Sys().(*syscall.Stat_t); ok {
		return int(s.Uid), true
	}
	return 0, false
}

// fileGroup returns the gid of a file's group
func fileGroup(st os.FileInfo) (int, bool) {
	if s, ok := st.Sys().(*syscall.Stat_t); ok {
		return int(s.Gid), true
	}
	return 0, false
}
