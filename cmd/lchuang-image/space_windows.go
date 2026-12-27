//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

func availableBytes(p string) (uint64, error) {
	ptr, e := syscall.UTF16PtrFromString(p)
	if e != nil {
		return 0, e
	}
	var free, total, totalFree uint64
	k := syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")
	r, _, e := k.Call(uintptr(unsafe.Pointer(ptr)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&totalFree)))
	if r == 0 {
		return 0, fmt.Errorf("disk-space query failed: %v", e)
	}
	return free, nil
}
