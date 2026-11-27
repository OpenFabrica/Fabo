package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The ext4 superblock sits 1 KiB into the device. Its total block count,
// metadata included, is what a resize compares with: statfs leaves metadata
// out of f_blocks.
const (
	ext4SuperOffset = 1024
	ext4SuperLen    = 1024
	ext4SuperMagic  = 0xEF53
	ext4Incompat64  = 0x80
	// EXT4_IOC_RESIZE_FS is _IOW('f', 16, __u64) on both guest architectures.
	ext4ResizeFS = 0x40086610
)

// superblockBlocks reads the total block count from an ext4 superblock.
func superblockBlocks(sb []byte) (uint64, error) {
	if len(sb) < ext4SuperLen {
		return 0, fmt.Errorf("short ext4 superblock")
	}
	if magic := binary.LittleEndian.Uint16(sb[0x38:]); magic != ext4SuperMagic {
		return 0, fmt.Errorf("unexpected ext4 superblock magic 0x%04x", magic)
	}
	blocks := uint64(binary.LittleEndian.Uint32(sb[0x04:]))
	if binary.LittleEndian.Uint32(sb[0x60:])&ext4Incompat64 != 0 {
		blocks |= uint64(binary.LittleEndian.Uint32(sb[0x150:])) << 32
	}
	return blocks, nil
}

// growDisk expands the ext4 filesystem mounted at mountpoint to the size of
// device. The host only ever extends the backing file, so this grows the
// filesystem once after the disk was made larger and is a no-op otherwise.
func growDisk(device, mountpoint string) error {
	disk, err := os.Open(device)
	if err != nil {
		return err
	}
	defer disk.Close()
	bytes, err := disk.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	sb := make([]byte, ext4SuperLen)
	if _, err := disk.ReadAt(sb, ext4SuperOffset); err != nil {
		return err
	}
	current, err := superblockBlocks(sb)
	if err != nil {
		return err
	}
	fs, err := os.Open(mountpoint)
	if err != nil {
		return err
	}
	defer fs.Close()
	var stat unix.Statfs_t
	if err := unix.Fstatfs(int(fs.Fd()), &stat); err != nil {
		return fmt.Errorf("data disk statfs: %w", err)
	}
	if stat.Bsize <= 0 {
		return fmt.Errorf("invalid ext4 block size")
	}
	blocks := uint64(bytes) / uint64(stat.Bsize)
	if blocks <= current {
		return nil
	}
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, fs.Fd(), ext4ResizeFS, uintptr(unsafe.Pointer(&blocks))); errno != 0 {
		return fmt.Errorf("grow ext4 data disk from %d to %d blocks: %w", current, blocks, errno)
	}
	return nil
}
