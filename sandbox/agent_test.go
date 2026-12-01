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

const sessions = "/v2/harness-runtime/sessions"

func session(id string, status godo.HostedAgentSessionStatus, sandboxID string) string {
	return fmt.Sprintf(`{"session":{"session_id":%q,"status":%q,"sandbox_id":%q,"config_id":"cfg-1","created_at":"2026-11-20T12:00:00Z","last_event_at":"2026-11-20T12:00:00Z"}}`,
		id, status, sandboxID)
}

func readySession() string {
	return session("s-1", godo.HostedAgentSessionStatusReady, "sb-1")
}

func newAgent(t *testing.T) (*api, *sandbox.AgentSandbox) {
	t.Helper()
	a, c := newAPI(t)
	a.handlers["POST "+sessions] = reply(201, readySession())
	box, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{Agent: &sandbox.Agent{Harness: "opencode"}})
	if err != nil {
		t.Fatal(err)
	}
	return a, box
}

func TestCreateAgentSendsTheManifestAndReturnsAnAgentSandbox(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+sessions] = func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("name") != "demo" || q.Get("manage_model_access_key") != "true" || r.Header.Get("Content-Type") != "application/x-yaml" {
			t.Errorf("query %v, content type %q", q, r.Header.Get("Content-Type"))
		}
		reply(201, readySession())(w, r)
	}
	box, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{
		Name: "demo",
		Agent: &sandbox.Agent{
			Harness:     "opencode",
			Model:       "anthropic-claude-sonnet-5.5",
			Env:         map[string]string{"A": "1"},
			Secrets:     map[string]string{"KEY": "k"},
			Permissions: &sandbox.Permissions{Default: sandbox.Ask, Allow: []sandbox.ToolRule{sandbox.Bash("git *")}},
		},
		Image:   ptr(sandbox.Named("acme-tools")),
		Egress:  sandbox.EgressHosts("api.github.com"),
		Secrets: map[string]sandbox.Secret{"TOKEN": {Value: "t"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if box.SessionID() != "s-1" || box.SandboxID() != "sb-1" || box.Status() != godo.HostedAgentSessionStatusReady {
		t.Errorf("box = %s %s %s", box.SessionID(), box.SandboxID(), box.Status())
	}
	m := a.bodies[0]
	env, _ := m["env"].(map[string]interface{})
	secrets, _ := m["secrets"].(map[string]interface{})
	perms, _ := m["permissions"].(map[string]interface{})
	rules, _ := perms["rules"].([]interface{})
	if m["harness"] != "opencode" || m["template"] != "acme-tools" || env["HARNESS_INFERENCE_MODEL"] != "anthropic-claude-sonnet-5.5" ||
		env["A"] != "1" || secrets["KEY"] != "k" || secrets["TOKEN"] != "t" || perms["default"] != "ask" || len(rules) != 1 {
		t.Errorf("manifest = %v", m)
	}
	if hosts, _ := m["egress"].([]interface{}); len(hosts) != 1 || hosts[0] != "api.github.com" {
		t.Errorf("egress = %v", m["egress"])
	}
}

func ptr[T any](v T) *T { return &v }

func TestCreateAgentRefusesBeforeAnyRequest(t *testing.T) {
	a, c := newAPI(t)
	hosted := sandbox.Secret{Value: "v", Hosts: []string{"api.example.com"}}
	cases := map[string]*sandbox.AgentParams{
		"nil":            nil,
		"neither":        {},
		"both":           {Agent: &sandbox.Agent{Harness: "opencode"}, Manifest: []byte("harness: opencode")},
		"no agent":       {Agent: &sandbox.Agent{Harness: "none"}},
		"manifest none":  {Manifest: []byte("harness: sandbox\n")},
		"manifest json":  {Manifest: []byte(`{"env":{}}`)},
		"layered":        {Manifest: []byte("harness: opencode"), Egress: sandbox.EgressNone()},
		"model twice":    {Agent: &sandbox.Agent{Harness: "opencode", Model: "m", Env: map[string]string{"HARNESS_INFERENCE_MODEL": "x"}}},
		"bound secret":   {Agent: &sandbox.Agent{Harness: "opencode"}, Secrets: map[string]sandbox.Secret{"K": hosted}},
		"duplicate":      {Agent: &sandbox.Agent{Harness: "opencode", Secrets: map[string]string{"K": "1"}}, Secrets: map[string]sandbox.Secret{"K": {Value: "2"}}},
		"registry image": {Agent: &sandbox.Agent{Harness: "opencode"}, Image: ptr(sandbox.FromRegistry("ghcr.io/a/b@sha256:1"))},
		"bad default":    {Agent: &sandbox.Agent{Harness: "opencode", Permissions: &sandbox.Permissions{Default: "maybe"}}},
	}
	for name, p := range cases {
		if _, err := c.CreateAgent(context.Background(), p); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if len(a.calls) != 0 {
		t.Errorf("requests: %v", a.calls)
	}
	_, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{Agent: &sandbox.Agent{Harness: "opencode"}, Secrets: map[string]sandbox.Secret{"K": hosted}})
	if !sandbox.IsUnsupported(err) {
		t.Errorf("host-bound secret: %v", err)
	}
}

func TestCreateAgentAcceptsAYAMLManifestAndCanSkipTheManagedKey(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+sessions] = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("manage_model_access_key") {
			t.Errorf("query = %v", r.URL.Query())
		}
		reply(201, readySession())(w, r)
	}
	_, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{
		Manifest: []byte("harness: opencode\nenv: {}\n"), ManageModelAccessKey: ptr(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(a.raw[0]) != "harness: opencode\nenv: {}\n" {
		t.Errorf("body = %q", a.raw[0])
	}
}

func TestCreateAgentWaitsUntilTheSessionIsReady(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+sessions] = reply(201, session("s-1", godo.HostedAgentSessionStatusProvisioning, ""))
	var reads atomic.Int32
	a.handlers["GET "+sessions+"/s-1"] = func(w http.ResponseWriter, r *http.Request) {
		if reads.Add(1) < 2 {
			reply(200, session("s-1", godo.HostedAgentSessionStatusProvisioning, ""))(w, r)
			return
		}
		reply(200, readySession())(w, r)
	}
	box, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{
		Agent: &sandbox.Agent{Harness: "opencode"}, Wait: &sandbox.WaitOptions{PollInterval: time.Millisecond},
	})
	if err != nil {
		t.Fatal(err)
	}
	if box.SandboxID() != "sb-1" || box.Files == nil {
		t.Errorf("sandbox id %q", box.SandboxID())
	}
}

func TestCreateAgentNoWaitReturnsAtOnce(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+sessions] = reply(201, session("s-1", godo.HostedAgentSessionStatusProvisioning, ""))
	box, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{Agent: &sandbox.Agent{Harness: "opencode"}, NoWait: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.calls) != 1 || box.SandboxID() != "" {
		t.Errorf("calls %v, sandbox %q", a.calls, box.SandboxID())
	}
	if _, err := box.IsRunning(context.Background()); err == nil || !strings.Contains(err.Error(), "no sandbox yet") {
		t.Errorf("err = %v", err)
	}
}

func TestCreateAgentDestroysASessionThatFails(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+sessions] = reply(201, session("s-1", godo.HostedAgentSessionStatusFailed, ""))
	a.handlers["DELETE "+sessions+"/s-1"] = reply(204, "")
	a.handlers["DELETE /v2/harness-runtime/configs/cfg-1"] = reply(204, "")
	_, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{Agent: &sandbox.Agent{Harness: "opencode"}})
	if err == nil || !strings.Contains(err.Error(), "will not become ready") {
		t.Errorf("err = %v", err)
	}
	if len(a.calls) != 3 {
		t.Errorf("calls = %v", a.calls)
	}
}

func TestSandboxCallsGoToTheSandboxAPIByTheSessionsSandboxID(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["GET /v2/sandboxes/sb-1"] = reply(200, `{"sandbox":`+raw("sb-1", godo.SandboxStateRunning)+`}`)
	a.handlers["POST /v2/sandboxes/sb-1/pause"] = reply(200, `{"sandbox":`+raw("sb-1", godo.SandboxStatePaused)+`}`)
	a.handlers["GET /v2/sandboxes/sb-1/commands"] = reply(200, `{"commands":[{"pid":42,"cmd":"bash"}]}`)
	ctx := context.Background()
	if ok, err := box.IsRunning(ctx); err != nil || !ok {
		t.Errorf("IsRunning = %v, %v", ok, err)
	}
	if err := box.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	if cmds, err := box.Commands.List(ctx); err != nil || len(cmds) != 1 {
		t.Fatalf("Commands.List = %v, %v", cmds, err)
	}
	for _, call := range a.calls[1:] {
		if !strings.Contains(call, "/v2/sandboxes/sb-1") {
			t.Errorf("call %s is not on the sandbox API", call)
		}
	}
}

func TestKillDestroysTheSessionAndItsConfig(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["DELETE "+sessions+"/s-1"] = reply(204, "")
	a.handlers["DELETE /v2/harness-runtime/configs/cfg-1"] = reply(204, "")
	ctx := context.Background()
	if ok, err := box.Kill(ctx); err != nil || !ok {
		t.Fatalf("Kill = %v, %v", ok, err)
	}
	want := []string{"POST " + sessions, "DELETE " + sessions + "/s-1", "DELETE /v2/harness-runtime/configs/cfg-1"}
	if strings.Join(a.calls, ",") != strings.Join(want, ",") {
		t.Errorf("calls = %v", a.calls)
	}
}

func TestKillOfAGoneSessionIsFalseAndStillDeletesTheConfig(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["DELETE "+sessions+"/s-1"] = reply(404, `{"id":"not_found","message":"session not found"}`)
	a.handlers["DELETE /v2/harness-runtime/configs/cfg-1"] = reply(204, "")
	ok, err := box.Kill(context.Background())
	if err != nil || ok {
		t.Fatalf("Kill = %v, %v", ok, err)
	}
	if a.calls[len(a.calls)-1] != "DELETE /v2/harness-runtime/configs/cfg-1" {
		t.Errorf("calls = %v", a.calls)
	}
}

func TestKillKeepsAConfigAnotherSessionStillUses(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["DELETE "+sessions+"/s-1"] = reply(204, "")
	a.handlers["DELETE /v2/harness-runtime/configs/cfg-1"] = reply(409, `{"id":"conflict","message":"in use"}`)
	if ok, err := box.Kill(context.Background()); err != nil || !ok {
		t.Errorf("Kill = %v, %v", ok, err)
	}
}

func TestDeleteRefusesPurgeHistory(t *testing.T) {
	a, box := newAgent(t)
	_, err := box.Delete(context.Background(), &sandbox.DeleteOptions{PurgeHistory: true})
	if !sandbox.IsUnsupported(err) || len(a.calls) != 1 {
		t.Errorf("err = %v, calls = %v", err, a.calls)
	}
}

func TestGetSessionAndListSessions(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["GET "+sessions+"/s-1"] = reply(200, readySession())
	a.handlers["GET "+sessions] = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("status") != "SESSION_STATUS_READY" || r.URL.Query().Get("page_size") != "5" {
			t.Errorf("query = %v", r.URL.Query())
		}
		reply(200, `{"sessions":[{"session_id":"s-1","sandbox_id":"sb-1"},{"session_id":"s-2","sandbox_id":"sb-2"}]}`)(w, r)
	}
	ctx := context.Background()
	box, err := c.GetSession(ctx, "s-1")
	if err != nil || box.SandboxID() != "sb-1" {
		t.Fatalf("GetSession = %v, %v", box, err)
	}
	var ids []string
	for b, err := range c.ListSessions(&sandbox.ListSessionsParams{Status: godo.HostedAgentSessionStatusReady, Limit: 5}).All(ctx) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.SessionID()+"/"+b.SandboxID())
	}
	if strings.Join(ids, ",") != "s-1/sb-1,s-2/sb-2" {
		t.Errorf("ids = %v", ids)
	}
	if _, err := c.GetSession(ctx, " "); err == nil {
		t.Error("blank session id accepted")
	}
}
