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
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func probe(url string) string {
	return "curl -sS -m 10 -o /dev/null -w 'HTTP %{http_code}' " + url
}

func main() {
	ctx := context.Background()

	c, err := sandbox.NewClient(nil)
	if err != nil {
		fail(err)
	}
	sb, err := c.Create(ctx, &sandbox.CreateParams{
		Network: &godo.SandboxNetwork{AllowHosts: []string{"api.github.com"}},
	})
	if err != nil {
		fail(err)
	}
	defer sb.Kill(ctx)

	for _, host := range []string{"api.github.com", "example.com"} {
		res, err := sb.Exec.RunShell(ctx, probe("https://"+host), nil)
		if err != nil {
			fail(err)
		}
		out := strings.TrimSpace(res.Stdout)
		if out == "" {
			out = strings.TrimSpace(res.Stderr)
		}
		fmt.Printf("%-16s exit %d  %s\n", host, res.ExitCode, out)
	}

	// Bad combinations are refused before a request is sent.
	off := false
	_, err = c.Create(ctx, &sandbox.CreateParams{
		Network:             &godo.SandboxNetwork{AllowHosts: []string{"a.example.com"}},
		AllowInternetAccess: &off,
	})
	fmt.Println("refused  :", err)
}

// fail prints the error with the request ID when the API sent one, then exits.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
