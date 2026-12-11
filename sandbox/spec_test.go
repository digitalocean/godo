package sandbox_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func createBare(t *testing.T, p *sandbox.CreateParams) (*api, error) {
	t.Helper()
	a, c := newAPI(t)
	a.handlers["POST /v2/sandboxes"] = reply(201, `{"sandbox":`+raw("sb-1", godo.SandboxStateRunning)+`}`)
	_, err := c.Create(context.Background(), p)
	return a, err
}

func TestBareCreateAcceptsImageEgressAndSecrets(t *testing.T) {
	a, err := createBare(t, &sandbox.CreateParams{
		Image:   ptr(sandbox.Named("acme-tools")),
		Egress:  sandbox.EgressNone(),
		EnvVars: map[string]string{"A": "1"},
		Secrets: map[string]sandbox.Secret{"B": {Value: "2"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	b := a.bodies[0]
	env, _ := b["env_vars"].(map[string]interface{})
	if b["template"] != "acme-tools" || b["allow_internet_access"] != false || env["A"] != "1" || env["B"] != "2" {
		t.Errorf("body = %v", b)
	}
}

func TestBareCreateEgressForms(t *testing.T) {
	open, _ := createBare(t, &sandbox.CreateParams{Egress: sandbox.EgressUnrestricted()})
	if open.bodies[0]["allow_internet_access"] != true {
		t.Errorf("unrestricted: %v", open.bodies[0])
	}
	none, _ := createBare(t, &sandbox.CreateParams{Egress: sandbox.EgressHosts()})
	if none.bodies[0]["allow_internet_access"] != false {
		t.Errorf("empty host list: %v", none.bodies[0])
	}
	a, err := createBare(t, &sandbox.CreateParams{Egress: sandbox.EgressHosts("example.com")})
	if !sandbox.IsUnsupported(err) || len(a.calls) != 0 {
		t.Errorf("host list: %v, calls %v", err, a.calls)
	}
}

func TestBareCreateRefusesBeforeAnyRequest(t *testing.T) {
	allow := false
	cases := map[string]*sandbox.CreateParams{
		"image and template": {Image: ptr(sandbox.Coding()), Template: "x"},
		"egress and access":  {Egress: sandbox.EgressNone(), AllowInternetAccess: &allow},
		"registry image":     {Image: ptr(sandbox.FromRegistry("r/i@sha256:1"))},
		"builder step":       {Image: ptr(sandbox.Coding().AptInstall("ffmpeg"))},
		"other environment":  {Image: ptr(sandbox.Browser())},
		"ubuntu":             {Image: ptr(sandbox.Ubuntu("24.04"))},
		"dockerfile":         {Image: ptr(sandbox.FromDockerfile("./Dockerfile"))},
		"blank name":         {Image: ptr(sandbox.Named(" "))},
		"bound secret":       {Secrets: map[string]sandbox.Secret{"K": {Value: "v", URL: "https://x"}}},
		"duplicate":          {EnvVars: map[string]string{"K": "1"}, Secrets: map[string]sandbox.Secret{"K": {Value: "2"}}},
	}
	for name, p := range cases {
		a, err := createBare(t, p)
		if err == nil || len(a.calls) != 0 {
			t.Errorf("%s: err %v, calls %v", name, err, a.calls)
		}
	}
	if _, err := createBare(t, &sandbox.CreateParams{Image: ptr(sandbox.Ubuntu("24.04"))}); !sandbox.IsUnsupported(err) {
		t.Errorf("ubuntu: %v", err)
	}
}

func TestCodingImageIsTheDefaultTemplate(t *testing.T) {
	a, err := createBare(t, &sandbox.CreateParams{Image: ptr(sandbox.Coding())})
	if err != nil || a.bodies[0]["template"] != sandbox.DefaultTemplate {
		t.Errorf("err %v, body %v", err, a.bodies)
	}
}

func TestAgentEgressForms(t *testing.T) {
	for name, tc := range map[string]struct {
		egress sandbox.Egress
		want   string
	}{
		"none":         {sandbox.EgressNone(), `"allow_internet_access":false`},
		"unrestricted": {sandbox.EgressUnrestricted(), `"allow_internet_access":true`},
		"empty":        {sandbox.EgressHosts(), `"allow_internet_access":false`},
		"ips":          {sandbox.EgressAllow([]string{"a.com"}, []string{"1.2.3.4"}), `"network":{"allow_hosts":["a.com"],"allow_ips":["1.2.3.4"]}`},
	} {
		a, c := newAPI(t)
		a.handlers["POST "+sandboxes] = reply(201, agentCreated(godo.SandboxStateRunning))
		if _, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{Agent: &sandbox.Agent{Harness: "opencode"}, Egress: tc.egress}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(a.raw[0]), tc.want) {
			t.Errorf("%s: body = %s", name, a.raw[0])
		}
	}
}

func TestPermissionsPutDenyBeforeAllow(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+sandboxes] = reply(201, agentCreated(godo.SandboxStateRunning))
	_, err := c.CreateAgent(context.Background(), &sandbox.AgentParams{Agent: &sandbox.Agent{
		Harness: "opencode",
		Permissions: &sandbox.Permissions{
			Allow: []sandbox.ToolRule{sandbox.Tool("file.read"), sandbox.Bash("git *")},
			Deny:  []sandbox.ToolRule{sandbox.Bash("rm -rf *")},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := `"rules":[{"tool":"bash","match":{"command":"rm -rf *"},"action":"deny"},{"tool":"file.read","action":"allow"},{"tool":"bash","match":{"command":"git *"},"action":"allow"}]`
	if !strings.Contains(string(a.raw[0]), want) {
		t.Errorf("body = %s", a.raw[0])
	}
	_, err = c.CreateAgent(context.Background(), &sandbox.AgentParams{Agent: &sandbox.Agent{
		Harness: "opencode", Permissions: &sandbox.Permissions{Allow: []sandbox.ToolRule{sandbox.Bash(" ")}},
	}})
	if err == nil {
		t.Error("an empty Bash pattern was accepted")
	}
}

func TestBuildSavesARegistryImageAsATemplate(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST /v2/sandboxes/templates"] = reply(201, `{"template":`+tplJSON("t-1", godo.SandboxTemplateStatusPending)+`}`)
	a.handlers["GET /v2/sandboxes/templates/t-1"] = reply(200, `{"template":`+tplJSON("t-1", godo.SandboxTemplateStatusReady)+`}`)
	tpl, err := sandbox.FromRegistry("ghcr.io/acme/tools@sha256:1").Build(context.Background(), c, "my-template",
		&sandbox.BuildOptions{Wait: &sandbox.WaitOptions{PollInterval: time.Millisecond}})
	if err != nil || tpl.Status() != godo.SandboxTemplateStatusReady {
		t.Fatalf("Build = %v, %v", tpl, err)
	}
	if a.bodies[0]["source_oci_ref"] != "ghcr.io/acme/tools@sha256:1" || a.bodies[0]["name"] != "my-template" {
		t.Errorf("body = %v", a.bodies[0])
	}
	for name, img := range map[string]sandbox.Image{
		"coding":  sandbox.Coding(),
		"steps":   sandbox.FromRegistry("r/i").Run("make"),
		"ubuntu":  sandbox.Ubuntu("24.04"),
		"named":   sandbox.Named("x"),
		"harness": sandbox.FromRegistry("r/i").WithHarness("opencode"),
	} {
		if _, err := img.Build(context.Background(), c, "n", nil); !sandbox.IsUnsupported(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAFailedBuildIsABuildError(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["GET /v2/sandboxes/templates/t-1"] = reply(200, `{"template":`+tplJSON("t-1", godo.SandboxTemplateStatusFailed)+`}`)
	a.handlers["GET /v2/sandboxes/templates/t-1/builds"] = reply(200, `{"builds":[{"build_id":"b","template_id":"t-1","status":"TEMPLATE_BUILD_STATUS_FAILED","error":"image not found","updated_at":"2026-11-20T12:00:00Z"}]}`)
	tpl, _ := c.GetTemplate(context.Background(), "t-1")
	err := tpl.WaitUntilReady(context.Background(), nil)
	var be *sandbox.BuildError
	if !errors.As(err, &be) || be.TemplateID != "t-1" || be.Log != "image not found" {
		t.Errorf("err = %v", err)
	}
}

func TestListImagesListsTemplates(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["GET /v2/sandboxes/templates"] = reply(200, `{"templates":[`+tplJSON("t-1", godo.SandboxTemplateStatusReady)+`]}`)
	page, err := c.ListImages(nil).NextItems(context.Background())
	if err != nil || len(page) != 1 {
		t.Errorf("page = %v, %v", page, err)
	}
}

func TestExecStreamYieldsChunksThenTheResult(t *testing.T) {
	a, sb := sandboxWithCommands(t)
	a.handlers[execPath] = reply(200, stdout([]byte("one\n"))+stderr([]byte("warn\n"))+stdout([]byte("two\n"))+execExit(0, "5"))
	s := sb.Exec.Stream(context.Background(), []string{"sh", "-c", "x"}, nil)
	var got []string
	for c := range s.Chunks() {
		got = append(got, c.Stream+":"+c.Text)
	}
	res, err := s.Wait()
	if err != nil || !res.OK || res.Stdout != "one\ntwo\n" {
		t.Fatalf("result = %+v, %v", res, err)
	}
	if strings.Join(got, "|") != "stdout:one\n|stderr:warn\n|stdout:two\n" {
		t.Errorf("chunks = %q", got)
	}
}

func TestExecStreamWaitWithoutReadingAndEarlyExit(t *testing.T) {
	a, sb := sandboxWithCommands(t)
	a.handlers[execPath] = reply(200, stdout([]byte("a"))+stdout([]byte("b"))+execExit(0, "1"))
	res, err := sb.Exec.Stream(context.Background(), []string{"x"}, nil).Wait()
	if err != nil || res.Stdout != "ab" {
		t.Errorf("Wait = %+v, %v", res, err)
	}
	s := sb.Exec.Stream(context.Background(), []string{"x"}, nil)
	for range s.Chunks() {
		break
	}
	s.Wait() // must not hang
}

func TestErrorHelpersUnderTheSpecNames(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["GET /v2/sandboxes/sb-1"] = reply(401, `{"id":"unauthorized","message":"no"}`)
	_, err := c.Get(context.Background(), "sb-1")
	if !sandbox.IsAuthError(err) || sandbox.IsStateError(err) {
		t.Errorf("err = %v", err)
	}
	var _ *sandbox.NotSupportedError = &sandbox.UnsupportedError{}
}

func TestNewClientReadsDigitalOceanToken(t *testing.T) {
	t.Setenv("DIGITALOCEAN_ACCESS_TOKEN", "")
	t.Setenv("DIGITALOCEAN_TOKEN", "fallback")
	if _, err := sandbox.NewClient(nil); err != nil {
		t.Errorf("err = %v", err)
	}
}
