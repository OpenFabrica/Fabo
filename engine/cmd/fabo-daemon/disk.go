//go:build linux || (darwin && cgo)

package main

import (
	"fmt"
	"math"
	"os"
)

const (
	gib = 1 << 30
	// defaultDiskGB is the size of the data disk template (make disk).
	defaultDiskGB = 64
	// maxDiskGB is the largest size Settings offers for a disk smaller than it.
	maxDiskGB = 1024
)

// diskGB is the size of the data disk at path in whole GiB, rounded up, and
// never below the template size: a disk that is not there yet is made from
// the template.
func diskGB(path string) uint64 {
	info, err := os.Stat(path)
	if err != nil || info.Size() <= 0 {
		return defaultDiskGB
	}
	return max(defaultDiskGB, (uint64(info.Size())+gib-1)/gib)
}

// diskBounds is the range Settings offers: never below the disk as it is
// (it does not shrink), and up to maxDiskGB or the requested size if larger.
func diskBounds(current, requested uint64) (uint64, uint64) {
	return current, max(maxDiskGB, current, requested)
}

// validDiskGB rejects sizes that do not fit in a file length.
func validDiskGB(size uint64) bool {
	return size <= math.MaxInt64/gib
}

// growDisk extends the sparse data disk at path to size GiB before the VM
// opens it. It never shrinks the file; the guest grows the filesystem into
// the new space when it mounts the disk.
func growDisk(path string, size uint64) error {
	if path == "" || size == 0 || !validDiskGB(size) {
		return nil
	}
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if want := int64(size * gib); info.Size() < want {
		// Extending leaves a hole rather than allocating the space.
		if err := file.Truncate(want); err != nil {
			return fmt.Errorf("grow VM data disk to %d GiB: %w", size, err)
		}
		return file.Sync()
	}
	return nil
}
