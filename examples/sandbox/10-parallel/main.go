// Command parallel runs three sandboxes at the same time.
//
//	go run ./examples/sandbox/10-parallel
//
// You should see three lines, one per sandbox, each with its own id and output,
// and all three sandboxes deleted at the end. It takes about as long as one.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	// 1. Make a client.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}

	// 2. Start three goroutines. Each one makes its own sandbox, runs a command
	// and deletes the sandbox when its function returns, also after an error.
	// Each writes only to its own slot, so no lock is needed.
	start := time.Now()
	lines := make([]string, 3)
	errs := make([]error, 3)
	var wg sync.WaitGroup
	for i := range lines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sb, err := c.Create(ctx, nil)
			if err != nil {
				errs[i] = err
				return
			}
			defer sb.Kill(ctx)
			res, err := sb.Exec.RunShell(ctx, fmt.Sprintf("echo job %d on $(hostname)", i+1), nil)
			if err != nil {
				errs[i] = err
				return
			}
			lines[i] = sb.ID() + " -> " + strings.TrimSpace(res.Stdout)
		}()
	}

	// 3. Wait for all three.
	wg.Wait()

	// 4. Print the results, or stop on the first error.
	for i := range lines {
		if errs[i] != nil {
			panic(errs[i])
		}
		fmt.Println(lines[i])
	}
	fmt.Printf("done in %.1fs, all sandboxes deleted\n", time.Since(start).Seconds())
}
