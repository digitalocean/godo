// Command agent-sandbox-skills gives an agent inline skills: reusable
// instructions it loads when a task matches.
//
//	go run ./examples/agent-sandbox-skills
//
// This calls the model, so it spends inference budget. Set MODEL to choose one.
//
// You should see the skill names the sandbox reports, then the agent answering a
// request the skill covers, in the style the skill asks for. The sandbox is
// deleted when main returns.
//
// A skill is an inline Agent Skill: name (lowercase letters, digits and
// hyphens), description (when the agent should use it) and instructions (the
// markdown it follows) are required; license, metadata and allowed_tools are
// optional. The platform installs the skills in the agent's workspace when the
// sandbox boots, and the agent decides from the description when to use one.
// sandbox.Agent has no Skills field, so the skills go in a Manifest: it holds the
// whole agent spec (harness, model, permissions, system_prompt, skills, tools)
// and CreateAgent splits it into the create request. Skills guide the agent,
// they do not restrict it: permissions still decide what it may do. Get returns
// the sandbox with Info.Agent, which lists the skills it was created with.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/digitalocean/godo/sandbox"
)

const manifest = `harness: opencode
model: %s
system_prompt: Answer briefly.
skills:
  - name: shout
    description: "Use when the user asks you to shout a word: answer in upper case."
    instructions: |
      # Shout

      When asked to shout a word, reply with only that word in UPPER CASE
      followed by three exclamation marks.
  - name: release-notes
    description: Use when asked to draft release notes from a list of changes.
    instructions: |
      # Release notes

      Group the changes under Added, Changed and Fixed, one bullet each, in the
      Keep a Changelog format.
    allowed_tools: [file.read]
`

func main() {
	ctx := context.Background()
	model := os.Getenv("MODEL")
	if model == "" {
		model = "anthropic-claude-sonnet-5.5"
	}

	// 1. Make a client and create the agent sandbox with the skills.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}
	box, err := c.CreateAgent(ctx, &sandbox.AgentParams{Manifest: []byte(fmt.Sprintf(manifest, model))})
	if err != nil {
		panic(err)
	}
	defer box.Kill(ctx)

	// 2. The sandbox reports the skills it was created with.
	got, err := c.Get(ctx, box.ID())
	if err != nil {
		panic(err)
	}
	if got.Info.Agent != nil {
		for _, s := range got.Info.Agent.Skills {
			fmt.Println("skill  :", s.Name)
		}
	}

	// 3. A request the shout skill covers. Its text streams as it arrives.
	result, err := box.Agent.Run(ctx, "Please shout the word hello.", &sandbox.AgentRunOptions{
		OnText: func(text string) { fmt.Print(text) },
	})
	if err != nil {
		panic(err)
	}
	fmt.Println("\ncompleted:", result.Completed)
}
