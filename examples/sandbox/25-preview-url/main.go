// Command previewurl publishes an HTTPS preview URL for a port inside the
// sandbox, waits until it is ready, and fetches it with the team token.
//
//	go run ./examples/sandbox/25-preview-url
//
// You should see a READY preview URL for port 8080, a second call for the same
// port return the same hostname, and an HTTP 200 with "hello from the sandbox".
// Requests to the URL need your DigitalOcean token as a Bearer header; it is
// not an anonymous link.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

const port int64 = 8080

func main() {
	ctx := context.Background()
	token := os.Getenv("DIGITALOCEAN_ACCESS_TOKEN")
	if token == "" {
		panic("DIGITALOCEAN_ACCESS_TOKEN is required")
	}

	// 1. Make a client and a sandbox that may publish this port.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}
	sb, err := c.Create(ctx, &sandbox.CreateParams{IngressPorts: []int64{port}})
	if err != nil {
		panic(err)
	}
	defer sb.Kill(ctx)

	// 2. Start a tiny HTTP server in the sandbox on 0.0.0.0:port.
	server, err := sb.Commands.Start(ctx, "bash", &sandbox.StartOptions{
		Args: []string{"-lc", fmt.Sprintf(`python3 -u -c "
from http.server import BaseHTTPRequestHandler, HTTPServer
class H(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b'hello from the sandbox')
    def log_message(self, *a): pass
HTTPServer(('0.0.0.0', %d), H).serve_forever()
"`, port)},
	})
	if err != nil {
		panic(err)
	}
	defer server.Signal(ctx, godo.SandboxCommandSignalKill)
	time.Sleep(time.Second)

	// 3. Publish the preview URL and wait until it serves requests.
	preview, err := sb.GetPreviewURL(ctx, port)
	if err != nil {
		panic(err)
	}
	if err := preview.WaitUntilReady(ctx, nil); err != nil {
		panic(err)
	}
	fmt.Println("preview:", preview.URL(), preview.State())

	// 4. The same port keeps the same hostname.
	again, err := sb.GetPreviewURL(ctx, port)
	if err != nil {
		panic(err)
	}
	fmt.Println("same   :", again.URL() == preview.URL())

	// 5. Hit the URL with the team token.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, preview.URL(), nil)
	if err != nil {
		panic(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		panic(err)
	}
	fmt.Println("fetch  :", resp.StatusCode, string(body))
}
