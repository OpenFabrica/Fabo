package guestagent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"

	"github.com/OpenFabrica/Fabo/engine/internal/diskusage"
	"golang.org/x/sys/unix"
)

type usageTask struct {
	kind, name, path string
	cacheLayer       bool
}

func measureUsage(ctx context.Context, layers *LayerStore, runtime *Runtime) []string {
	var lines []string
	var tasks []usageTask

	queue := func(kind, root, child string) {
		entries, err := os.ReadDir(root)
		if err != nil {
			return
		}
		for _, entry := range entries {
			name := entry.Name()
			if !entry.IsDir() || strings.ContainsAny(name, " \t\r\n") {
				continue
			}
			tasks = append(tasks, usageTask{kind: kind, name: name, path: filepath.Join(root, name, child)})
		}
	}

	if layers != nil {
		if entries, err := os.ReadDir(layers.dir); err == nil {
			for _, entry := range entries {
				name := entry.Name()
				if !entry.IsDir() || strings.ContainsAny(name, " \t\r\n") || !layers.has(name) {
					continue
				}
				if size, ok := layers.cachedSize(name); ok {
					lines = append(lines, fmt.Sprintf("l %s %d", name, size))
					continue
				}
				tasks = append(tasks, usageTask{kind: "l", name: name, path: filepath.Join(layers.dir, name), cacheLayer: true})
			}
		}
	}
	if runtime != nil {
		queue("c", runtime.dir, "upper")
		if runtime.vm && runtime.volumeRoot != "" {
			queue("v", runtime.volumeRoot, "_data")
			// The data disk itself, for the host's low-space warning. A
			// host that does not know the kind skips these lines.
			var disk unix.Statfs_t
			if err := unix.Statfs(runtime.volumeRoot, &disk); err == nil && disk.Bsize > 0 {
				lines = append(lines, fmt.Sprintf("d total %d", disk.Blocks*uint64(disk.Bsize)), fmt.Sprintf("d free %d", disk.Bavail*uint64(disk.Bsize)))
			}
		}
	}

	if len(tasks) > 0 {
		results := make([]string, len(tasks))
		workers := min(len(tasks), max(2, min(8, goruntime.GOMAXPROCS(0)*2)))
		jobs := make(chan int, len(tasks))
		for i := range tasks {
			jobs <- i
		}
		close(jobs)

		var wg sync.WaitGroup
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				for i := range jobs {
					if ctx.Err() != nil {
						return
					}
					task := tasks[i]
					size, err := diskusage.Allocated(ctx, task.path)
					if err != nil {
						continue
					}
					if task.cacheLayer && layers != nil && layers.has(task.name) {
						layers.storeSize(task.name, size)
					}
					results[i] = fmt.Sprintf("%s %s %d", task.kind, task.name, size)
				}
			}()
		}
		wg.Wait()
		for _, line := range results {
			if line != "" {
				lines = append(lines, line)
			}
		}
	}
	return lines
}
