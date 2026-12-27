//go:build linux || darwin

package main

import "syscall"

func availableBytes(p string) (uint64, error) {
	var s syscall.Statfs_t
	e := syscall.Statfs(p, &s)
	return uint64(s.Bavail) * uint64(s.Bsize), e
}
