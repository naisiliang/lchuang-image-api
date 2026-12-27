//go:build !linux && !darwin && !windows

package main

import "errors"

func availableBytes(string) (uint64, error) {
	return 0, errors.New("platform disk-space check unavailable")
}
