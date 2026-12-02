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
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	c, err := sandbox.NewClient(nil)
	if err != nil {
		fail(err)
	}

	start := time.Now()
	lines := make([]string, 3)
	errs := make([]error, 3)
	var wg sync.WaitGroup
	for i := range lines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lines[i], errs[i] = work(ctx, c, i+1)
		}()
	}
	wg.Wait()

	for i, line := range lines {
		if errs[i] != nil {
			fail(errs[i])
		}
		fmt.Println(line)
	}
	fmt.Printf("done in %.1fs, all sandboxes deleted\n", time.Since(start).Seconds())
}

// work owns one sandbox. It is deleted when work returns, even on an error.
func work(ctx context.Context, c *sandbox.Client, n int) (string, error) {
	sb, err := c.Create(ctx, nil)
	if err != nil {
		return "", err
	}
	defer sb.Kill(ctx)
	res, err := sb.Exec.RunShell(ctx, fmt.Sprintf("echo job %d on $(hostname)", n), nil)
	if err != nil {
		return "", err
	}
	return sb.ID() + " -> " + strings.TrimSpace(res.Stdout), nil
}

// fail logs the error and, for an API error, the request ID to quote in a bug report.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
