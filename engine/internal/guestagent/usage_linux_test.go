package guestagent

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestMeasureUsageCachesImmutableLayersAndPrunesSidecar(t *testing.T) {
	dir := t.TempDir()
	layers, err := OpenLayers(dir)
	if err != nil {
		t.Fatal(err)
	}
	digest := strings.Repeat("a", 64)
	layerDir := filepath.Join(dir, digest)
	if err := os.Mkdir(layerDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layerDir, "blob"), make([]byte, 8192), 0644); err != nil {
		t.Fatal(err)
	}
	// Incomplete layer without .done marker must be skipped.
	if lines := measureUsage(t.Context(), layers, nil); len(lines) != 0 {
		t.Fatalf("incomplete layer was measured: %v", lines)
	}
	if err := os.WriteFile(filepath.Join(dir, digest+".done"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	lines := measureUsage(t.Context(), layers, nil)
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "l "+digest+" ") {
		t.Fatalf("unexpected usage lines: %v", lines)
	}
	firstSize, err := strconv.ParseUint(strings.Fields(lines[0])[2], 10, 64)
	if err != nil || firstSize == 0 {
		t.Fatalf("invalid first layer size: %q (%v)", lines[0], err)
	}
	// Sidecar file should be persisted for subsequent VM boots.
	sidecar, err := os.ReadFile(filepath.Join(dir, digest+".size"))
	if err != nil || strings.TrimSpace(string(sidecar)) != strconv.FormatUint(firstSize, 10) {
		t.Fatalf("sidecar mismatch: %q, %v", string(sidecar), err)
	}
	// Reopen store (simulating VM restart) and verify cached sidecar is reused.
	reopened, err := OpenLayers(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, digest+".size"), []byte("123456"), 0600); err != nil {
		t.Fatal(err)
	}
	lines = measureUsage(t.Context(), reopened, nil)
	if len(lines) != 1 || lines[0] != "l "+digest+" 123456" {
		t.Fatalf("reopened store did not use sidecar cache: %v", lines)
	}
	// Pruning removes both the layer and its .size sidecar.
	if err := reopened.prune(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, digest+".size")); !os.IsNotExist(err) {
		t.Fatalf("prune left .size sidecar behind: %v", err)
	}
	if _, ok := reopened.cachedSize(digest); ok {
		t.Fatal("prune left digest in memory cache")
	}
}
