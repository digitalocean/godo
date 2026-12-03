// Command templates lists your templates; optionally builds one from a
// container image, reads its builds, starts a rebuild and deletes it.
//
//	go run ./examples/sandbox/08-templates
//	TEMPLATE_IMAGE=registry.example.com/team/image:tag go run ./examples/sandbox/08-templates
//
// You should see your custom templates (the built-in coding-base is not
// listed). With TEMPLATE_IMAGE set, the program builds a template (a few
// minutes), prints its record and builds, runs one command in a sandbox made
// from it, starts and waits for a second build with Update, then deletes the
// sandbox and the template.
//
// The godo SDK has no Image helpers (Image.coding(), Image.named(...)): a
// template is always built from a TEMPLATE_IMAGE reference.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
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

	// 2. List your custom templates.
	n := 0
	for t, err := range c.ListTemplates(nil).All(ctx) {
		if err != nil {
			panic(err)
		}
		n++
		fmt.Println(" ", t.ID(), t.Name(), t.Status())
	}
	fmt.Printf("%d custom template(s)\n", n)

	// 3. Stop here unless you gave an image to build from.
	image := os.Getenv("TEMPLATE_IMAGE")
	if image == "" {
		fmt.Println("\nTo build a template, set TEMPLATE_IMAGE=<registry/repository:tag> and run again.")
		return
	}

	// 4. Create a template. This starts a build. Delete the template when main
	// returns.
	t, err := c.CreateTemplate(ctx, &sandbox.TemplateParams{
		Name:         fmt.Sprintf("example-%d", time.Now().Unix()),
		SourceOCIRef: image,
	})
	if err != nil {
		panic(err)
	}
	defer t.Delete(ctx)
	fmt.Println("\nbuilding:", t.ID(), t.Status())

	// 5. Wait for the build to finish.
	if err := t.WaitUntilReady(ctx, &sandbox.WaitOptions{Timeout: 8 * time.Minute}); err != nil {
		panic(err)
	}
	fmt.Println("ready   :", t.Status())

	// 6. Get the template again by id.
	got, err := c.GetTemplate(ctx, t.ID())
	if err != nil {
		panic(err)
	}
	fmt.Println("get     :", got.Name(), got.Status())

	// 7. Read its builds. A failed build has its message in Error.
	firstBuild := ""
	for b, err := range t.Builds(0).All(ctx) {
		if err != nil {
			panic(err)
		}
		if firstBuild == "" {
			firstBuild = b.ID
		}
		fmt.Println("build   :", b.ID, b.Status, b.Error)
	}
	build, err := t.Build(ctx, firstBuild)
	if err != nil {
		panic(err)
	}
	fmt.Println("build get:", build.ID, build.Status, build.CreatedAt.Format(time.RFC3339))

	// 8. Start a sandbox from the template and run a command in it.
	sb, err := c.Create(ctx, &sandbox.CreateParams{Template: t.Name()})
	if err != nil {
		panic(err)
	}
	defer sb.Kill(ctx)
	res, err := sb.Exec.RunShell(ctx, "echo built from my image", nil)
	if err != nil {
		panic(err)
	}
	fmt.Println("from it :", strings.TrimSpace(res.Stdout))

	// 9. Update starts a new build. A template with an active build cannot be
	// deleted, so wait for this one to finish too.
	if err := t.Update(ctx, &sandbox.TemplateUpdate{SourceOCIRef: image}); err != nil {
		panic(err)
	}
	fmt.Println("update  :", t.Status())
	if err := t.WaitUntilReady(ctx, &sandbox.WaitOptions{Timeout: 8 * time.Minute}); err != nil {
		panic(err)
	}
	fmt.Println("rebuilt :", t.Status())
}
