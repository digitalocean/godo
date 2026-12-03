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
	"strings"
	"time"

	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	// 1. Make a client and a sandbox. The sandbox is deleted when main returns.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}
	sb, err := c.Create(ctx, nil)
	if err != nil {
		panic(err)
	}
	defer sb.Kill(ctx)

	// 2. Cwd and EnvVars: they apply to this one command only.
	r, err := sb.Exec.RunShell(ctx, "pwd && echo GREETING=$GREETING", &sandbox.ExecOptions{
		Cwd:     "/tmp",
		EnvVars: map[string]string{"GREETING": "hi"},
	})
	if err != nil {
		panic(err)
	}
	fmt.Println("cwd + env       :", strings.Fields(r.Stdout))

	// 3. Shell versus argv: RunShell uses a shell, so $HOME is expanded.
	r, err = sb.Exec.RunShell(ctx, "echo $HOME", nil)
	if err != nil {
		panic(err)
	}
	fmt.Println("shell string    :", strings.TrimSpace(r.Stdout))

	// 4. Run takes an argv: no shell, so $HOME is printed as it is.
	r, err = sb.Exec.Run(ctx, []string{"echo", "$HOME"}, nil)
	if err != nil {
		panic(err)
	}
	fmt.Println("argv            :", strings.TrimSpace(r.Stdout))

	// 5. Timeout is a time.Duration, rounded up to whole seconds.
	r, err = sb.Exec.RunShell(ctx, "echo quick", &sandbox.ExecOptions{Timeout: 30 * time.Second})
	if err != nil {
		panic(err)
	}
	fmt.Println("with timeout    :", strings.TrimSpace(r.Stdout))

	// 6. A non-zero exit is data in the result, not an error.
	failed, err := sb.Exec.RunShell(ctx, "echo oops >&2; exit 3", nil)
	if err != nil {
		panic(err)
	}
	fmt.Printf("failing command : ok=%v exit_code=%d stderr=%q\n",
		failed.OK, failed.ExitCode, strings.TrimSpace(failed.Stderr))

	// 7. Check turns a non-zero exit into a *CommandError that carries the result.
	_, err = sb.Exec.RunShell(ctx, "echo about to fail; exit 4", &sandbox.ExecOptions{Check: true})
	var cmdErr *sandbox.CommandError
	if !errors.As(err, &cmdErr) {
		panic(fmt.Sprintf("expected a CommandError, got %v", err))
	}
	fmt.Printf("CommandError    : exit_code=%d stdout=%q\n",
		cmdErr.Result.ExitCode, strings.TrimSpace(cmdErr.Result.Stdout))
}
