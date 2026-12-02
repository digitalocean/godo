// Command templates lists your templates; optionally builds one from a
// container image, reads its builds, starts a rebuild and deletes it.
//
//	go run ./examples/sandbox/08-templates
//	TEMPLATE_IMAGE=registry.example.com/team/image:tag go run ./examples/sandbox/08-templates
//
// You should see your custom templates (the built-in coding-base is not
// listed). With TEMPLATE_IMAGE set, the program builds a template (a few
// minutes), prints its record and builds, runs one command in a sandbox made
// from it, starts and waits for a second build with Update, then deletes the sandbox and the
// template.
//
// The godo SDK has no Image helpers (Image.coding(), Image.named(...)): a
// template is always built from a TEMPLATE_IMAGE reference.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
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

	n := 0
	for t, err := range c.ListTemplates(nil).All(ctx) {
		if err != nil {
			fail(err)
		}
		n++
		fmt.Println(" ", t.ID(), t.Name(), t.Status())
	}
	fmt.Printf("%d custom template(s)\n", n)

	image := os.Getenv("TEMPLATE_IMAGE")
	if image == "" {
		fmt.Println("\nTo build a template, set TEMPLATE_IMAGE=<registry/repository:tag> and run again.")
		return
	}

	t, err := c.CreateTemplate(ctx, &sandbox.TemplateParams{
		Name:         fmt.Sprintf("example-%d", time.Now().Unix()),
		SourceOCIRef: image,
	})
	if err != nil {
		fail(err)
	}
	// Always delete the template.
	defer func() {
		deleted, err := t.Delete(ctx)
		if err != nil {
			log.Println("delete template:", err)
		}
		fmt.Println("template deleted:", deleted)
	}()
	fmt.Println("\nbuilding:", t.ID(), t.Status())

	if err := t.WaitUntilReady(ctx, &sandbox.WaitOptions{Timeout: 8 * time.Minute}); err != nil {
		fail(err)
	}
	fmt.Println("ready   :", t.Status())

	got, err := c.GetTemplate(ctx, t.ID())
	if err != nil {
		fail(err)
	}
	fmt.Println("get     :", got.Name(), got.Status())

	// Builds lists every build of the template; Build fetches one. A failed
	// build has its error in Error.
	showBuilds(ctx, t)

	sb, err := c.Create(ctx, &sandbox.CreateParams{Template: t.Name()})
	if err != nil {
		fail(err)
	}
	defer sb.Kill(ctx)
	res, err := sb.Exec.RunShell(ctx, "echo built from my image", nil)
	if err != nil {
		fail(err)
	}
	fmt.Println("from it :", strings.TrimSpace(res.Stdout))

	// Update starts a new build. A template with an active build cannot be
	// deleted (400), so wait for it too.
	if err := t.Update(ctx, &sandbox.TemplateUpdate{SourceOCIRef: image}); err != nil {
		fail(err)
	}
	fmt.Println("update  :", t.Status())
	showBuilds(ctx, t)
	if err := t.WaitUntilReady(ctx, &sandbox.WaitOptions{Timeout: 8 * time.Minute}); err != nil {
		fail(err)
	}
	fmt.Println("rebuilt :", t.Status())
}

func showBuilds(ctx context.Context, t *sandbox.Template) {
	var first string
	for b, err := range t.Builds(0).All(ctx) {
		if err != nil {
			fail(err)
		}
		if first == "" {
			first = b.ID
		}
		fmt.Println("build   :", b.ID, b.Status, b.Error)
	}
	if first != "" {
		b, err := t.Build(ctx, first)
		if err != nil {
			fail(err)
		}
		fmt.Println("build get:", b.ID, b.Status, b.CreatedAt.Format(time.RFC3339))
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
