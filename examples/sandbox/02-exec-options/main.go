// Command exec-options shows the options of Exec.RunShell: Cwd, EnvVars,
// Timeout, argv versus shell, a failing command and Check.
//
//	go run ./examples/sandbox/02-exec-options
//
// You should see the working directory, an env var, a timeout, a failing
// command that returns ok false without an error, and a CommandError caught
// with its result.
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
	sb, err := c.Create(ctx, nil)
	if err != nil {
		fail(err)
	}
	defer sb.Kill(ctx)

	// Cwd and EnvVars apply to this one command.
	r, err := sb.Exec.RunShell(ctx, "pwd && echo GREETING=$GREETING", &sandbox.ExecOptions{
		Cwd:     "/tmp",
		EnvVars: map[string]string{"GREETING": "hi"},
	})
	if err != nil {
		fail(err)
	}
	fmt.Println("cwd + env       :", strings.Fields(r.Stdout))

	// RunShell runs in a shell. Run takes an argv: no shell, so no $VARS or pipes.
	r, err = sb.Exec.RunShell(ctx, "echo $HOME", nil)
	if err != nil {
		fail(err)
	}
	fmt.Println("shell string    :", strings.TrimSpace(r.Stdout))
	r, err = sb.Exec.Run(ctx, []string{"echo", "$HOME"}, nil)
	if err != nil {
		fail(err)
	}
	fmt.Println("argv            :", strings.TrimSpace(r.Stdout))

	// Timeout is a time.Duration, rounded up to whole seconds.
	r, err = sb.Exec.RunShell(ctx, "echo quick", &sandbox.ExecOptions{Timeout: 30 * time.Second})
	if err != nil {
		fail(err)
	}
	fmt.Println("with timeout    :", strings.TrimSpace(r.Stdout))

	// A non-zero exit is returned in the result, not as an error.
	failed, err := sb.Exec.RunShell(ctx, "echo oops >&2; exit 3", nil)
	if err != nil {
		fail(err)
	}
	fmt.Printf("failing command : ok=%v exit_code=%d stderr=%q\n",
		failed.OK, failed.ExitCode, strings.TrimSpace(failed.Stderr))

	// Check turns a non-zero exit into a *CommandError, which carries the result.
	_, err = sb.Exec.RunShell(ctx, "echo about to fail; exit 4", &sandbox.ExecOptions{Check: true})
	var cmdErr *sandbox.CommandError
	if errors.As(err, &cmdErr) {
		fmt.Printf("CommandError    : exit_code=%d stdout=%q\n",
			cmdErr.Result.ExitCode, strings.TrimSpace(cmdErr.Result.Stdout))
	} else if err != nil {
		fail(err)
	}
}

// fail logs the error and, for an API error, the request ID to quote in a bug report.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
