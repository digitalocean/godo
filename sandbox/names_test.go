package sandbox_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

const holderID = "01a0ef1a-d873-793d-ae6a-5dd6239be62a"

func named(id, name string, state godo.SandboxState) string {
	return fmt.Sprintf(`{"sandbox_id":%q,"template":"coding-base","state":%q,"name":%q,"labels":{"launch":%q}}`, id, state, name, name)
}

const nameConflict = `{"id":"name_conflict","message":"name taken","sandbox_id":"` + holderID + `","request_id":"r"}`

var fastWait = &sandbox.WaitOptions{PollInterval: time.Millisecond}

func TestCreateSendsNameAndLabels(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST /v2/sandboxes"] = reply(201, `{"sandbox":`+named("sb-1", "launch-7f3a", godo.SandboxStateRunning)+`}`)

	sb, err := c.Create(context.Background(), &sandbox.CreateParams{
		Name:   "launch-7f3a",
		Labels: map[string]string{"launch": "launch-7f3a"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := a.bodies[0]
	if got["name"] != "launch-7f3a" || !reflect.DeepEqual(got["labels"], map[string]any{"launch": "launch-7f3a"}) {
		t.Errorf("name and labels not sent: %+v", got)
	}
	if sb.Name() != "launch-7f3a" || sb.Labels()["launch"] != "launch-7f3a" {
		t.Errorf("Name() = %q, Labels() = %v", sb.Name(), sb.Labels())
	}
}

func TestCreateRejectsBadNamesAndLabels(t *testing.T) {
	a, c := newAPI(t)
	tooMany := map[string]string{}
	for i := range 51 {
		tooMany[fmt.Sprintf("k%d", i)] = "v"
	}
	for name, p := range map[string]*sandbox.CreateParams{
		"name too long":       {Name: strings.Repeat("a", 65)},
		"name bad char":       {Name: "a b"},
		"name starts with -":  {Name: "-a"},
		"name ends with .":    {Name: "a."},
		"name in UUID form":   {Name: holderID},
		"too many labels":     {Labels: tooMany},
		"label key empty":     {Labels: map[string]string{"": "v"}},
		"label key colon":     {Labels: map[string]string{"a:b": "v"}},
		"label key too long":  {Labels: map[string]string{strings.Repeat("k", 64): "v"}},
		"label value long":    {Labels: map[string]string{"k": strings.Repeat("v", 256)}},
		"label value control": {Labels: map[string]string{"k": "a\nb"}},
	} {
		if _, err := c.Create(context.Background(), p); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if len(a.calls) != 0 {
		t.Errorf("requests were sent: %v", a.calls)
	}

	a.handlers["POST /v2/sandboxes"] = reply(201, `{"sandbox":`+raw("sb-1", godo.SandboxStateRunning)+`}`)
	if _, err := c.Create(context.Background(), &sandbox.CreateParams{
		Name:   "A1._-z",
		Labels: map[string]string{"k": "", strings.Repeat("k", 63): strings.Repeat("v", 255)},
	}); err != nil {
		t.Errorf("valid name and labels: %v", err)
	}
}

func TestListResendsFiltersOnEveryPage(t *testing.T) {
	a, c := newAPI(t)
	var queries []string
	a.handlers["GET /v2/sandboxes"] = func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		if r.URL.Query().Get("page_token") == "" {
			fmt.Fprint(w, `{"sandboxes":[`+raw("a", godo.SandboxStateRunning)+`],"next_page_token":"t2"}`)
			return
		}
		fmt.Fprint(w, `{"sandboxes":[`+raw("b", godo.SandboxStateRunning)+`]}`)
	}
	labels := map[string]string{"rollout": "r-1", "launch": "l-1"}
	pages := c.List(&sandbox.ListParams{Name: "n", Labels: labels, Template: "coding-base", State: godo.SandboxStateRunning})
	labels["late"] = "change"
	for _, err := range pages.All(context.Background()) {
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(queries) != 2 {
		t.Fatalf("queries = %v", queries)
	}
	for _, q := range queries {
		for _, want := range []string{"name=n", "template=coding-base", "state=SANDBOX_STATE_RUNNING", "label=launch%3Al-1&label=rollout%3Ar-1"} {
			if !strings.Contains(q, want) {
				t.Errorf("query %q is missing %q", q, want)
			}
		}
		if strings.Contains(q, "label=late") {
			t.Errorf("query %q has a label added after List", q)
		}
	}
}

func TestIsNameConflict(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST /v2/sandboxes"] = reply(409, nameConflict)
	_, err := c.Create(context.Background(), &sandbox.CreateParams{Name: "taken"})
	id, ok := sandbox.IsNameConflict(err)
	if !ok || id != holderID {
		t.Errorf("IsNameConflict = %q, %v", id, ok)
	}
	if !sandbox.IsConflict(err) {
		t.Error("a name conflict is not IsConflict")
	}

	a.handlers["POST /v2/sandboxes"] = reply(409, `{"id":"conflict","message":"busy"}`)
	_, err = c.Create(context.Background(), &sandbox.CreateParams{Name: "taken"})
	if _, ok := sandbox.IsNameConflict(err); ok {
		t.Error("a plain conflict matched IsNameConflict")
	}
	if _, ok := sandbox.IsNameConflict(errors.New("x")); ok {
		t.Error("a non-API error matched IsNameConflict")
	}
}

func TestGetByNameOrID(t *testing.T) {
	a, c := newAPI(t)
	ctx := context.Background()
	a.handlers["GET /v2/sandboxes/"+holderID] = reply(200, `{"sandbox":`+raw(holderID, godo.SandboxStateRunning)+`}`)
	var names []string
	a.handlers["GET /v2/sandboxes"] = func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		names = append(names, name)
		switch name {
		case "launch-7f3a":
			fmt.Fprint(w, `{"sandboxes":[`+named("sb-1", "Launch-7F3A", godo.SandboxStateRunning)+`]}`)
		case "dup":
			fmt.Fprint(w, `{"sandboxes":[`+named("sb-1", "dup", godo.SandboxStateRunning)+`,`+named("sb-2", "dup", godo.SandboxStateRunning)+`]}`)
		case "ignored":
			// A server that ignores the filter returns other sandboxes.
			fmt.Fprint(w, `{"sandboxes":[`+named("sb-3", "other", godo.SandboxStateRunning)+`]}`)
		default:
			fmt.Fprint(w, `{"sandboxes":[]}`)
		}
	}

	sb, err := c.GetByNameOrID(ctx, holderID)
	if err != nil || sb.ID() != holderID {
		t.Fatalf("by ID = %+v, %v", sb, err)
	}
	if len(names) != 0 {
		t.Errorf("an ID was looked up by name: %v", names)
	}

	sb, err = c.GetByNameOrID(ctx, "launch-7f3a")
	if err != nil || sb.ID() != "sb-1" {
		t.Fatalf("by name = %+v, %v", sb, err)
	}

	for _, name := range []string{"missing", "ignored"} {
		_, err = c.GetByNameOrID(ctx, name)
		var nf *sandbox.NameNotFoundError
		if !sandbox.IsNotFound(err) || !errors.As(err, &nf) || nf.Name != name {
			t.Errorf("%s: err = %v, expected a NameNotFoundError", name, err)
		}
	}

	if _, err := c.GetByNameOrID(ctx, "dup"); err == nil || sandbox.IsNotFound(err) {
		t.Errorf("two matches: err = %v", err)
	}
	if _, err := c.GetByNameOrID(ctx, " "); err == nil {
		t.Error("a blank name returned no error")
	}
}

func TestGetOrCreateCreates(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST /v2/sandboxes"] = reply(201, `{"sandbox":`+named("sb-1", "n", godo.SandboxStateRunning)+`}`)
	sb, created, err := c.GetOrCreate(context.Background(), &sandbox.CreateParams{Name: "n"}, nil)
	if err != nil || !created || sb.ID() != "sb-1" {
		t.Errorf("GetOrCreate = %+v, %v, %v", sb, created, err)
	}
}

func TestGetOrCreateWaitsForTheHolder(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST /v2/sandboxes"] = reply(409, nameConflict)
	gets := 0
	a.handlers["GET /v2/sandboxes/"+holderID] = func(w http.ResponseWriter, r *http.Request) {
		gets++
		state := godo.SandboxStateCreating
		if gets > 2 {
			state = godo.SandboxStatePaused
		}
		fmt.Fprint(w, `{"sandbox":`+named(holderID, "n", state)+`}`)
	}
	sb, created, err := c.GetOrCreate(context.Background(), &sandbox.CreateParams{Name: "n", Template: "other"}, fastWait)
	if err != nil || created || sb.ID() != holderID || sb.State() != godo.SandboxStatePaused {
		t.Fatalf("GetOrCreate = %+v, %v, %v", sb, created, err)
	}
	if gets != 3 {
		t.Errorf("gets = %d, expected 3", gets)
	}
}

func TestGetOrCreateRetriesWhenTheHolderGoes(t *testing.T) {
	for name, holder := range map[string]http.HandlerFunc{
		"deleted": reply(404, `{"id":"not_found","message":"gone"}`),
		"failed":  reply(200, `{"sandbox":`+named(holderID, "n", godo.SandboxStateUnspecified)+`}`),
	} {
		t.Run(name, func(t *testing.T) {
			a, c := newAPI(t)
			posts := 0
			a.handlers["POST /v2/sandboxes"] = func(w http.ResponseWriter, r *http.Request) {
				posts++
				if posts == 1 {
					reply(409, nameConflict)(w, r)
					return
				}
				reply(201, `{"sandbox":`+named("sb-new", "n", godo.SandboxStateRunning)+`}`)(w, r)
			}
			a.handlers["GET /v2/sandboxes/"+holderID] = holder
			sb, created, err := c.GetOrCreate(context.Background(), &sandbox.CreateParams{Name: "n"}, fastWait)
			if err != nil || !created || sb.ID() != "sb-new" || posts != 2 {
				t.Errorf("GetOrCreate = %+v, %v, %v after %d creates", sb, created, err, posts)
			}
		})
	}
}

func TestGetOrCreateGivesUpAfterThreeCreates(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST /v2/sandboxes"] = reply(409, nameConflict)
	a.handlers["GET /v2/sandboxes/"+holderID] = reply(404, `{"id":"not_found","message":"gone"}`)
	_, _, err := c.GetOrCreate(context.Background(), &sandbox.CreateParams{Name: "n"}, fastWait)
	if err == nil || !sandbox.IsNotFound(err) {
		t.Errorf("err = %v", err)
	}
	posts := 0
	for _, call := range a.calls {
		if call == "POST /v2/sandboxes" {
			posts++
		}
	}
	if posts != 3 {
		t.Errorf("creates = %d, expected 3", posts)
	}
}

func TestGetOrCreateReturnsOtherErrors(t *testing.T) {
	a, c := newAPI(t)
	ctx := context.Background()
	if _, _, err := c.GetOrCreate(ctx, &sandbox.CreateParams{}, nil); err == nil {
		t.Error("no name returned no error")
	}
	if _, _, err := c.GetOrCreate(ctx, nil, nil); err == nil {
		t.Error("nil params returned no error")
	}

	a.handlers["POST /v2/sandboxes"] = reply(409, `{"id":"conflict","message":"busy"}`)
	if _, _, err := c.GetOrCreate(ctx, &sandbox.CreateParams{Name: "n"}, nil); !sandbox.IsConflict(err) {
		t.Errorf("plain conflict: err = %v", err)
	}

	a.handlers["POST /v2/sandboxes"] = reply(409, nameConflict)
	a.handlers["GET /v2/sandboxes/"+holderID] = reply(200, `{"sandbox":`+named(holderID, "n", godo.SandboxStateCreating)+`}`)
	_, _, err := c.GetOrCreate(ctx, &sandbox.CreateParams{Name: "n"}, &sandbox.WaitOptions{Timeout: 20 * time.Millisecond, PollInterval: time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "not running or paused in time") {
		t.Errorf("timeout: err = %v", err)
	}
}
