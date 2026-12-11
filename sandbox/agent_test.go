package sandbox_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

const sandboxes = "/v2/sandboxes"

func agentCreated(state godo.SandboxState) string {
	return `{"sandbox":` + raw("sb-1", state) + `}`
}

func newAgent(t *testing.T) (*api, *sandbox.AgentSandbox) {
	t.Helper()
	a, c := newAPI(t)
	a.handlers["POST "+sandboxes] = reply(201, agentCreated(godo.SandboxStateRunning))
	box, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{Agent: &sandbox.Agent{Harness: "claude-code"}})
	if err != nil {
		t.Fatal(err)
	}
	return a, box
}

func TestCreateAgentUsesTheSandboxCreateRouteWithAnAgent(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+sandboxes] = func(w http.ResponseWriter, r *http.Request) {
		reply(201, agentCreated(godo.SandboxStateRunning))(w, r)
	}
	box, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{
		Agent: &sandbox.Agent{
			Harness: "claude-code",
			Model:   "anthropic-claude-sonnet-4",
			Env:     map[string]string{"A": "1"},
			Secrets: map[string]string{"KEY": "k"},
			Permissions: &sandbox.Permissions{
				Default: sandbox.Ask,
				Allow:   []sandbox.ToolRule{sandbox.Bash("git *")},
				Deny:    []sandbox.ToolRule{sandbox.Bash("rm -rf *")},
			},
		},
		Image:   ptr(sandbox.Named("acme-tools")),
		Egress:  sandbox.EgressHosts("api.github.com"),
		Secrets: map[string]sandbox.Secret{"TOKEN": {Value: "t", URL: "https://api.example.com/v1/"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if box.SessionID() != "sb-1" || box.SandboxID() != "sb-1" || box.ID() != "sb-1" || box.State() != godo.SandboxStateRunning {
		t.Errorf("box = %s %s %s", box.SessionID(), box.SandboxID(), box.State())
	}
	b := a.bodies[0]
	agent, _ := b["agent"].(map[string]any)
	perms, _ := agent["permissions"].(map[string]any)
	rules, _ := perms["rules"].([]any)
	secrets, _ := agent["secrets"].(map[string]any)
	token, _ := secrets["TOKEN"].(map[string]any)
	env, _ := b["env_vars"].(map[string]any)
	net, _ := b["network"].(map[string]any)
	hosts, _ := net["allow_hosts"].([]any)
	if b["template"] != "acme-tools" || b["size_slug"] != sandbox.DefaultSize || agent["harness"] != "claude-code" ||
		agent["model"] != "anthropic-claude-sonnet-4" || env["A"] != "1" || perms["default"] != "ask" || len(rules) != 2 ||
		secrets["KEY"].(map[string]any)["value"] != "k" || token["value"] != "t" || token["url"] != "https://api.example.com/v1/" ||
		len(hosts) != 1 || hosts[0] != "api.github.com" {
		t.Errorf("body = %v", b)
	}
	// The first rule that matches applies, so a deny comes first.
	if first := rules[0].(map[string]any); first["action"] != "deny" || first["tool"] != "bash" {
		t.Errorf("rules = %v", rules)
	}
}

func TestCreateAgentDefaultsTheTemplateToTheHarness(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+sandboxes] = reply(201, agentCreated(godo.SandboxStateRunning))
	if _, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{Agent: &sandbox.Agent{Harness: "claude-code"}, Egress: sandbox.EgressNone()}); err != nil {
		t.Fatal(err)
	}
	if a.bodies[0]["template"] != "coding-claude-code" || a.bodies[0]["allow_internet_access"] != false {
		t.Errorf("body = %v", a.bodies[0])
	}
}

func ptr[T any](v T) *T { return &v }

func TestCreateAgentRefusesBeforeAnyRequest(t *testing.T) {
	a, c := newAPI(t)
	hosted := sandbox.Secret{Value: "v", Hosts: []string{"api.example.com"}}
	cc := &sandbox.Agent{Harness: "claude-code"}
	cases := map[string]*sandbox.AgentParams{
		"nil":            nil,
		"neither":        {},
		"both":           {Agent: cc, Manifest: []byte("harness: claude-code")},
		"no agent":       {Agent: &sandbox.Agent{Harness: "none"}},
		"manifest none":  {Manifest: []byte("harness: sandbox\n")},
		"manifest json":  {Manifest: []byte(`{"env":{}}`)},
		"layered":        {Manifest: []byte("harness: claude-code"), Egress: sandbox.EgressNone()},
		"bound secret":   {Agent: cc, Secrets: map[string]sandbox.Secret{"K": hosted}},
		"duplicate":      {Agent: &sandbox.Agent{Harness: "claude-code", Secrets: map[string]string{"K": "1"}}, Secrets: map[string]sandbox.Secret{"K": {Value: "2"}}},
		"env and secret": {Agent: &sandbox.Agent{Harness: "claude-code", Env: map[string]string{"K": "1"}, Secrets: map[string]string{"K": "2"}}},
		"registry image": {Agent: cc, Image: ptr(sandbox.FromRegistry("ghcr.io/a/b@sha256:1"))},
		"bad default":    {Agent: &sandbox.Agent{Harness: "claude-code", Permissions: &sandbox.Permissions{Default: "maybe"}}},
		"name":           {Agent: cc, Name: "demo"},
		"managed key":    {Agent: cc, ManageModelAccessKey: ptr(false)},
	}
	for name, p := range cases {
		if _, err := c.CreateAgent(context.Background(), p); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if len(a.calls) != 0 {
		t.Errorf("requests: %v", a.calls)
	}
	for _, p := range []*sandbox.AgentParams{cases["bound secret"], cases["name"], cases["managed key"]} {
		if _, err := c.CreateAgent(context.Background(), p); !sandbox.IsUnsupported(err) {
			t.Errorf("want an unsupported error, got %v", err)
		}
	}
}

func TestCreateAgentSplitsAManifest(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+sandboxes] = reply(201, agentCreated(godo.SandboxStateRunning))
	manifest := `
agent: claude-code
model: anthropic-claude-sonnet-4
template: acme-tools
size_slug: mars-4vcpu-8gb
workspace_id: ws-1
ingress_ports: [3000]
env:
  A: "1"
  HARNESS_INFERENCE_MODEL: ignored-by-model-key
secrets:
  KEY: k
  GH:
    value: v
    url: https://api.github.com/
    scheme: raw
permissions:
  default: ask
  rules:
    - {tool: bash, action: deny, match: {command: "rm *"}}
system_prompt: Be brief.
skills:
  - {name: review, description: d, instructions: i}
tools:
  - {name: do.actions}
egress:
  allow_hosts: [github.com]
  allow_ips: [1.2.3.4]
`
	if _, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{Manifest: []byte(manifest)}); err == nil || !strings.Contains(err.Error(), "model or env.HARNESS_INFERENCE_MODEL") {
		t.Fatalf("model twice: %v", err)
	}
	manifest = strings.Replace(manifest, "  HARNESS_INFERENCE_MODEL: ignored-by-model-key\n", "", 1)
	if _, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{Manifest: []byte(manifest)}); err != nil {
		t.Fatal(err)
	}
	b := a.bodies[0]
	agent := b["agent"].(map[string]any)
	env := b["env_vars"].(map[string]any)
	net := b["network"].(map[string]any)
	gh := agent["secrets"].(map[string]any)["GH"].(map[string]any)
	if b["template"] != "acme-tools" || b["size_slug"] != "mars-4vcpu-8gb" || b["workspace_id"] != "ws-1" || fmt.Sprint(b["ingress_ports"]) != "[3000]" ||
		env["A"] != "1" || agent["harness"] != "claude-code" || agent["model"] != "anthropic-claude-sonnet-4" || agent["system_prompt"] != "Be brief." ||
		agent["secrets"].(map[string]any)["KEY"].(map[string]any)["value"] != "k" || gh["scheme"] != "raw" || gh["url"] != "https://api.github.com/" ||
		len(agent["skills"].([]any)) != 1 || len(agent["tools"].([]any)) != 1 ||
		agent["permissions"].(map[string]any)["rules"].([]any)[0].(map[string]any)["match"].(map[string]any)["command"] != "rm *" ||
		fmt.Sprint(net["allow_hosts"]) != "[github.com]" || fmt.Sprint(net["allow_ips"]) != "[1.2.3.4]" {
		t.Errorf("body = %v", b)
	}
}

func TestCreateAgentManifestKeysWithNoHomeAreRefused(t *testing.T) {
	a, c := newAPI(t)
	for manifest, key := range map[string]string{
		"harness: claude-code\nname: demo\n":                                                     `"name"`,
		"harness: claude-code\nidle_timeout: 5\n":                                                `"idle_timeout"`,
		"harness: claude-code\nmounts: []\n":                                                     `"mounts"`,
		"harness: claude-code\nskills: [{name: a, description: b, instructions: c, bogus: 1}]\n": `"bogus"`,
		"harness: claude-code\npermissions: {bogus: 1}\n":                                        `"bogus"`,
		"harness: claude-code\nsecrets: {K: {value: v, bogus: 1}}\n":                             `"secrets.K.bogus"`,
		"harness: claude-code\nnetwork: {allow_hosts: [a.com], bogus: 1}\n":                      `"bogus"`,
		"apiVersion: agents.digitalocean.com/v1alpha1\nkind: Agent\n":                            `"apiVersion"`,
	} {
		_, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{Manifest: []byte(manifest)})
		if !sandbox.IsUnsupported(err) || !strings.Contains(err.Error(), "Manifest key "+key) {
			t.Errorf("%q: want an unsupported error naming %s, got %v", manifest, key, err)
		}
	}
	if len(a.calls) != 0 {
		t.Errorf("requests: %v", a.calls)
	}
}

func TestCreateAgentWaitsUntilTheSandboxIsRunning(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+sandboxes] = reply(201, agentCreated(godo.SandboxStateCreating))
	var reads atomic.Int32
	a.handlers["GET "+sandboxes+"/sb-1"] = func(w http.ResponseWriter, r *http.Request) {
		if reads.Add(1) < 2 {
			reply(200, agentCreated(godo.SandboxStateCreating))(w, r)
			return
		}
		reply(200, agentCreated(godo.SandboxStateRunning))(w, r)
	}
	box, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{
		Agent: &sandbox.Agent{Harness: "claude-code"}, Wait: &sandbox.WaitOptions{PollInterval: time.Millisecond},
	})
	if err != nil {
		t.Fatal(err)
	}
	if box.State() != godo.SandboxStateRunning {
		t.Errorf("state %q", box.State())
	}
}

func TestCreateAgentNoWaitReturnsAtOnce(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+sandboxes] = reply(201, agentCreated(godo.SandboxStateCreating))
	box, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{Agent: &sandbox.Agent{Harness: "claude-code"}, NoWait: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.calls) != 1 || box.State() != godo.SandboxStateCreating {
		t.Errorf("calls %v, state %q", a.calls, box.State())
	}
}

func TestCreateAgentDeletesASandboxThatDoesNotRun(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+sandboxes] = reply(201, agentCreated(godo.SandboxStatePaused))
	a.handlers["DELETE "+sandboxes+"/sb-1"] = reply(204, "")
	_, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{Agent: &sandbox.Agent{Harness: "claude-code"}})
	if err == nil || !strings.Contains(err.Error(), "will not become running") {
		t.Errorf("err = %v", err)
	}
	if len(a.calls) != 2 || a.calls[1] != "DELETE "+sandboxes+"/sb-1" {
		t.Errorf("calls = %v", a.calls)
	}
}

func TestAnAgentSandboxHasEveryBareSandboxFeature(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["POST "+sandboxes+"/sb-1/exec"] = reply(200, stdout([]byte("hi\n"))+execExit(0, "5"))
	a.handlers["GET "+sandboxes+"/sb-1/files/list"] = reply(200, `{"entries":[]}`)
	a.handlers["POST "+sandboxes+"/sb-1/snapshots"] = reply(202, `{"snapshot":`+snapJSON("snap-1", godo.SandboxSnapshotStateCreating, "")+`}`)
	a.handlers["GET "+sandboxes+"/sb-1"] = reply(200, agentCreated(godo.SandboxStateRunning))
	ctx := context.Background()
	res, err := box.Exec.RunShell(ctx, "echo hi", &sandbox.ExecOptions{EnvVars: map[string]string{"A": "1"}, Stdin: []byte("in"), OnStdout: func(string) {}})
	if err != nil || res.Stdout != "hi\n" {
		t.Fatalf("exec = %+v, %v", res, err)
	}
	if _, err := box.Files.List(ctx, "/workspace", nil); err != nil {
		t.Errorf("Files.List: %v", err)
	}
	if _, err := box.CreateSnapshot(ctx, nil); err != nil {
		t.Errorf("CreateSnapshot: %v", err)
	}
	if ok, err := box.IsRunning(ctx); err != nil || !ok {
		t.Errorf("IsRunning = %v, %v", ok, err)
	}
	if info, err := box.SandboxInfo(ctx); err != nil || info.ID != "sb-1" {
		t.Errorf("SandboxInfo = %v, %v", info, err)
	}
	if box.Commands == nil {
		t.Error("no Commands")
	}
	for _, call := range a.calls {
		if strings.Contains(call, "harness-runtime") {
			t.Errorf("call %s is on the harness API", call)
		}
	}
}

func TestPauseAndResumeUseTheSandboxRoutes(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["POST "+sandboxes+"/sb-1/pause"] = reply(200, agentCreated(godo.SandboxStatePaused))
	a.handlers["POST "+sandboxes+"/sb-1/resume"] = reply(200, agentCreated(godo.SandboxStateRunning))
	ctx := context.Background()
	if err := box.Pause(ctx); err != nil || box.State() != godo.SandboxStatePaused {
		t.Fatalf("pause: %s, %v", box.State(), err)
	}
	if err := box.Agent.Resume(ctx); err != nil || box.State() != godo.SandboxStateRunning {
		t.Fatalf("resume: %s, %v", box.State(), err)
	}
}

func TestKillDeletesTheSandboxOnly(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["DELETE "+sandboxes+"/sb-1"] = reply(204, "")
	if ok, err := box.Kill(context.Background()); err != nil || !ok {
		t.Fatalf("Kill = %v, %v", ok, err)
	}
	if strings.Join(a.calls, ",") != "POST "+sandboxes+",DELETE "+sandboxes+"/sb-1" {
		t.Errorf("calls = %v", a.calls)
	}
}

func TestKillOfAGoneSandboxIsFalse(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["DELETE "+sandboxes+"/sb-1"] = reply(404, `{"id":"not_found","message":"sandbox not found"}`)
	if ok, err := box.Kill(context.Background()); err != nil || ok {
		t.Fatalf("Kill = %v, %v", ok, err)
	}
}

func TestDeleteRefusesPurgeHistory(t *testing.T) {
	a, box := newAgent(t)
	_, err := box.Delete(context.Background(), &sandbox.DeleteOptions{PurgeHistory: true})
	if !sandbox.IsUnsupported(err) || len(a.calls) != 1 {
		t.Errorf("err = %v, calls = %v", err, a.calls)
	}
}

const agentField = `"agent":{"harness":"claude-code","model":"m1","permissions":{"default":"ask"}}`

func withAgentRec(id string) string {
	r := raw(id, godo.SandboxStateRunning)
	return `{"sandbox":` + r[:len(r)-1] + `,` + agentField + `}}`
}

func TestGetWithAgentBuildsAgentSandboxWithNoExtraRequest(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["GET "+sandboxes+"/sb-1"] = reply(200, withAgentRec("sb-1"))
	sb, err := c.Get(context.Background(), "sb-1")
	if err != nil || !sb.HasAgent() || sb.Info.Agent.Harness != "claude-code" || sb.Info.Agent.Model != "m1" ||
		sb.Info.Agent.Permissions == nil || len(sb.Info.Agent.Secrets) != 0 {
		t.Fatalf("Get = %+v, %v", sb.Info, err)
	}
	box, ok := sb.AsAgent()
	if !ok || box.Agent == nil || box.SessionID() != "sb-1" || box.Sandbox != sb {
		t.Fatalf("AsAgent = %v, %v", box, ok)
	}
	if len(a.calls) != 1 {
		t.Errorf("calls = %v", a.calls)
	}
}

func TestGetWithoutAgentIsBare(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["GET "+sandboxes+"/sb-1"] = reply(200, agentCreated(godo.SandboxStateRunning))
	ctx := context.Background()
	sb, err := c.Get(ctx, "sb-1")
	if err != nil || sb.HasAgent() {
		t.Fatalf("Get = %+v, %v", sb, err)
	}
	if box, ok := sb.AsAgent(); ok || box != nil {
		t.Errorf("AsAgent = %v, %v", box, ok)
	}
	if _, err := sb.Agent.Send(ctx, "hi"); !sandbox.IsUnsupported(err) {
		t.Errorf("bare Agent.Send err = %v", err)
	}
	if len(a.calls) != 1 {
		t.Errorf("calls = %v", a.calls)
	}
}

func TestListMixesAgentAndBare(t *testing.T) {
	a, c := newAPI(t)
	bare := raw("sb-1", godo.SandboxStateRunning)
	agent := withAgentRec("sb-2")
	agent = agent[len(`{"sandbox":`) : len(agent)-1]
	a.handlers["GET "+sandboxes] = reply(200, `{"sandboxes":[`+bare+`,`+agent+`]}`)
	items, err := c.List(nil).NextItems(context.Background())
	if err != nil || len(items) != 2 {
		t.Fatal(items, err)
	}
	if items[0].HasAgent() || !items[1].HasAgent() {
		t.Errorf("HasAgent = %v, %v", items[0].HasAgent(), items[1].HasAgent())
	}
	if box, ok := items[1].AsAgent(); !ok || box.SandboxID() != "sb-2" {
		t.Errorf("AsAgent = %v, %v", box, ok)
	}
	if len(a.calls) != 1 {
		t.Errorf("calls = %v", a.calls)
	}
}

func TestConnectWithAndWithoutAgent(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["GET "+sandboxes+"/sb-1"] = reply(200, withAgentRec("sb-1"))
	a.handlers["GET "+sandboxes+"/sb-2"] = reply(200, `{"sandbox":`+raw("sb-2", godo.SandboxStateRunning)+`}`)
	ctx := context.Background()
	sb, err := c.Connect(ctx, "sb-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sb.AsAgent(); !ok {
		t.Error("connect with agent: AsAgent false")
	}
	sb, err = c.Connect(ctx, "sb-2")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sb.AsAgent(); ok {
		t.Error("connect bare: AsAgent true")
	}
	if len(a.calls) != 2 {
		t.Errorf("calls = %v", a.calls)
	}
}
