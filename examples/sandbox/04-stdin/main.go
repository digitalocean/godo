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
	"fmt"
	"strings"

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

	// 2. Start cat in a session. Its stdin stays open until you close it.
	session, err := sb.Exec.Start(ctx, []string{"cat"}, nil)
	if err != nil {
		panic(err)
	}
	defer session.Close()

	// 3. Write two lines, then close stdin so cat sees the end of the file.
	if err := session.WriteStdin(ctx, []byte("first line\n"), false); err != nil {
		panic(err)
	}
	if err := session.WriteStdin(ctx, []byte("second line\n"), false); err != nil {
		panic(err)
	}
	if err := session.CloseStdin(ctx); err != nil {
		panic(err)
	}

	// 4. Wait for cat to finish and print what it echoed back.
	res, err := session.Wait(ctx, nil)
	if err != nil {
		panic(err)
	}
	fmt.Printf("cat printed: %q exit code %d\n", strings.Split(strings.TrimSpace(res.Stdout), "\n"), res.ExitCode)

	// 5. One shot: pass the whole input at once with the Stdin option.
	counted, err := sb.Exec.RunShell(ctx, "wc -l", &sandbox.ExecOptions{Stdin: []byte("a\nb\nc\n")})
	if err != nil {
		panic(err)
	}
	fmt.Println("wc -l      :", strings.TrimSpace(counted.Stdout))
}
