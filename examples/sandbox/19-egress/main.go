// Command egress shows egress allow lists: a sandbox that can reach only the
// hosts you name.
//
//	go run ./examples/sandbox/19-egress
//
// You should see a request to an allowed host succeed and a request to any
// other host fail.
//
// CreateParams.Network is set when the sandbox is created and cannot change
// afterward. It is not returned when you get the sandbox. A non-empty
// AllowHosts or AllowIPs turns on a default-deny proxy; the platform
// file-transfer host stays reachable. AllowHosts takes domains
// ("api.github.com", "*.example.com"), AllowIPs takes exact addresses. VPCUUID
// (and SubnetUUID) route egress through one of your VPCs. Do not combine
// Network with AllowInternetAccess false.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	// 1. Make a client.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}

	// 2. Create a sandbox that may reach only api.github.com. It is deleted when
	// main returns.
	sb, err := c.Create(ctx, &sandbox.CreateParams{
		Network: &godo.SandboxNetwork{AllowHosts: []string{"api.github.com"}},
	})
	if err != nil {
		panic(err)
	}
	defer sb.Kill(ctx)

	// 3. Request the allowed host. It should answer with an HTTP status.
	allowed, err := sb.Exec.RunShell(ctx, "curl -sS -m 10 -o /dev/null -w 'HTTP %{http_code}' https://api.github.com", nil)
	if err != nil {
		panic(err)
	}
	fmt.Printf("api.github.com   exit %d  %s\n", allowed.ExitCode, strings.TrimSpace(allowed.Stdout))
	if allowed.ExitCode != 0 {
		panic("the request to the allowed host failed: " + strings.TrimSpace(allowed.Stderr))
	}

	// 4. Request any other host. It should fail.
	blocked, err := sb.Exec.RunShell(ctx, "curl -sS -m 10 -o /dev/null -w 'HTTP %{http_code}' https://example.com", nil)
	if err != nil {
		panic(err)
	}
	fmt.Printf("example.com      exit %d  %s\n", blocked.ExitCode, strings.TrimSpace(blocked.Stderr))
	if blocked.ExitCode == 0 {
		panic("the request to a host that is not allowed worked, which it should not")
	}

	// 5. A bad combination is refused before any request is sent.
	off := false
	_, err = c.Create(ctx, &sandbox.CreateParams{
		Network:             &godo.SandboxNetwork{AllowHosts: []string{"a.example.com"}},
		AllowInternetAccess: &off,
	})
	if err == nil {
		panic("expected Network with AllowInternetAccess false to be refused")
	}
	fmt.Println("refused  :", err)
}
