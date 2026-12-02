// Command stdin sends input to a process: a live session, and the one-shot
// Stdin option.
//
//	go run ./examples/sandbox/04-stdin
//
// You should see cat echo back the two lines you wrote, with exit code 0, then
// "3" from wc -l.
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

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	c, err := sandbox.NewClient(nil)
	if err != nil {
		fail(err)
	}
	sb, err := c.Create(ctx, nil)
	if err != nil {
		fail(err)
	}
	defer sb.Kill(ctx)

	// 1. A live session: write, close stdin so cat sees end of file, then wait.
	session, err := sb.Exec.Start(ctx, []string{"cat"}, nil) // stdin stays open by default
	if err != nil {
		fail(err)
	}
	defer session.Close()
	for _, line := range []string{"first line\n", "second line\n"} {
		if err := session.WriteStdin(ctx, []byte(line), false); err != nil {
			fail(err)
		}
	}
	if err := session.CloseStdin(ctx); err != nil {
		fail(err)
	}
	res, err := session.Wait(ctx, nil)
	if err != nil {
		fail(err)
	}
	fmt.Printf("cat printed: %q exit code %d\n", strings.Split(strings.TrimSpace(res.Stdout), "\n"), res.ExitCode)

	// 2. One shot: pass the whole input with Stdin.
	counted, err := sb.Exec.RunShell(ctx, "wc -l", &sandbox.ExecOptions{Stdin: []byte("a\nb\nc\n")})
	if err != nil {
		fail(err)
	}
	fmt.Println("wc -l      :", strings.TrimSpace(counted.Stdout))
}

// fail logs the error and, for an API error, the request ID to quote in a bug report.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
