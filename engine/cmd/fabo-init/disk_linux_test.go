package main

import (
	"encoding/binary"
	"testing"
)

func TestSuperblockBlocks(t *testing.T) {
	sb := make([]byte, ext4SuperLen)
	if _, err := superblockBlocks(sb); err == nil {
		t.Fatal("a superblock without the ext4 magic was read")
	}
	binary.LittleEndian.PutUint16(sb[0x38:], ext4SuperMagic)
	binary.LittleEndian.PutUint32(sb[0x04:], 7)
	binary.LittleEndian.PutUint32(sb[0x150:], 1)
	if got, err := superblockBlocks(sb); err != nil || got != 7 {
		t.Fatalf("32-bit count: %d %v", got, err)
	}
	binary.LittleEndian.PutUint32(sb[0x60:], ext4Incompat64)
	if got, err := superblockBlocks(sb); err != nil || got != 1<<32|7 {
		t.Fatalf("64-bit count: %d %v", got, err)
	}
}
