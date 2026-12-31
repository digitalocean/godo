package main

import (
	"strings"
	"testing"
)

func TestResolveSchemaMergesAllOfRequired(t *testing.T) {
	doc := &openAPI{Components: &components{Schemas: map[string]*schema{}}}
	merged := resolveSchema(&schema{
		AllOf: []*schema{
			{Type: "object", Required: []string{"a"}, Properties: map[string]*schema{
				"a": {Type: "string"},
			}},
			{Type: "object", Required: []string{"b"}, Properties: map[string]*schema{
				"b": {Type: "integer"},
			}},
		},
	}, doc)
	if merged == nil {
		t.Fatal("expected merged schema")
	}
	got := strings.Join(merged.Required, ",")
	if got != "a,b" {
		t.Fatalf("required = %q, want a,b", got)
	}
	if len(merged.Properties) != 2 {
		t.Fatalf("properties = %d, want 2", len(merged.Properties))
	}
}

func TestGoIdentCommonInitialisms(t *testing.T) {
	cases := map[string]string{
		"droplet_id": "DropletID",
		"uuid":       "UUID",
		"vpc_uuid":   "VPCUUID",
		"api_url":    "APIURL",
	}
	for in, want := range cases {
		if got := goIdent(in); got != want {
			t.Errorf("goIdent(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestGoArgName(t *testing.T) {
	cases := map[string]string{
		"droplet_id": "dropletID",
		"id":         "id",
		"uuid":       "uuid",
		"tag_name":   "tagName",
		"type":       "typeArg",
	}
	for in, want := range cases {
		if got := goArgName(in); got != want {
			t.Errorf("goArgName(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestFinalizeMethodOptionsNoStutter(t *testing.T) {
	sm := serviceMethod{
		OperationID: "volumes_list",
		MethodName:  "List",
		IsList:      true,
		QueryParams: []queryParam{
			{Name: "name", GoName: "Name", GoType: "*string"},
			{Name: "page", GoName: "Page", GoType: "*int"},
		},
	}
	finalizeMethodOptions(&sm)
	if sm.OptionsType != "VolumesListOptions" {
		t.Fatalf("OptionsType=%q, want VolumesListOptions", sm.OptionsType)
	}
}

func TestBuildFuncParamsRequiredQuery(t *testing.T) {
	sm := serviceMethod{
		PathParams: []pathParam{{GoName: "id", GoType: "string"}},
		QueryParams: []queryParam{
			{Name: "tag_name", GoName: "tagName", GoType: "string", Required: true},
			{Name: "page", GoName: "Page", GoType: "*int", Required: false},
		},
		HasOptions:  true,
		OptionsType: "ListOptions",
	}
	got := buildFuncParams(sm)
	want := "id string, tagName string, opt *ListOptions"
	if got != want {
		t.Fatalf("FuncParams=%q, want %q", got, want)
	}
}

func TestExtractQueryRequiredUsesArgName(t *testing.T) {
	op := &operation{Parameters: []parameter{
		{Name: "tag_name", In: "query", Required: true, Schema: &schema{Type: "string"}},
		{Name: "page", In: "query", Required: false, Schema: &schema{Type: "integer"}},
	}}
	got := extractQueryParams(op, &openAPI{})
	if len(got) != 2 {
		t.Fatalf("len=%d", len(got))
	}
	if got[0].Name != "page" || got[0].GoName != "Page" {
		t.Fatalf("optional = %+v", got[0])
	}
	if got[1].Name != "tag_name" || got[1].GoName != "tagName" {
		t.Fatalf("required = %+v", got[1])
	}
}

func TestResponseRootFieldsOptionalScalars(t *testing.T) {
	fields := responseRootFields(map[string]*schema{
		"count": {Type: "integer"},
		"name":  {Type: "string"},
	}, []string{"name"}, nil)
	byName := map[string]modelField{}
	for _, f := range fields {
		byName[f.Name] = f
	}
	if byName["Count"].Type != "*int" || !strings.Contains(byName["Count"].Tag, "omitempty") {
		t.Fatalf("optional count field = %+v", byName["Count"])
	}
	if byName["Name"].Type != "string" || strings.Contains(byName["Name"].Tag, "omitempty") {
		t.Fatalf("required name field = %+v", byName["Name"])
	}
}

func TestMergePathItemParams(t *testing.T) {
	doc := &openAPI{}
	item := pathItem{Parameters: []parameter{{Name: "region", In: "query", Required: true}}}
	op := &operation{Parameters: []parameter{{Name: "page", In: "query"}}}
	merged := mergePathItemParams(item, op, doc)
	if len(merged.Parameters) != 2 {
		t.Fatalf("len=%d, want 2", len(merged.Parameters))
	}
	if merged.Parameters[0].Name != "region" || merged.Parameters[1].Name != "page" {
		t.Fatalf("order = %#v", merged.Parameters)
	}
	if len(op.Parameters) != 1 {
		t.Fatal("original operation should be unchanged")
	}
}

func TestMergePathItemParamsOperationOverrides(t *testing.T) {
	doc := &openAPI{}
	item := pathItem{Parameters: []parameter{
		{Name: "region", In: "query", Required: true, Schema: &schema{Type: "string"}},
	}}
	op := &operation{Parameters: []parameter{
		{Name: "region", In: "query", Required: false, Schema: &schema{Type: "string"}},
	}}
	merged := mergePathItemParams(item, op, doc)
	if len(merged.Parameters) != 1 {
		t.Fatalf("len=%d, want 1 (operation override)", len(merged.Parameters))
	}
	if merged.Parameters[0].Required {
		t.Fatal("operation-level required=false should win")
	}
}

func TestRootFieldsFromPropsHonorsRequired(t *testing.T) {
	fields := rootFieldsFromProps(map[string]*schema{
		"count": {Type: "integer"},
		"name":  {Type: "string"},
	}, []string{"name"}, nil)
	byName := map[string]modelField{}
	for _, f := range fields {
		byName[f.Name] = f
	}
	if byName["Name"].Type != "string" || strings.Contains(byName["Name"].Tag, "omitempty") {
		t.Fatalf("required name = %+v", byName["Name"])
	}
	if byName["Count"].Type != "*int" || !strings.Contains(byName["Count"].Tag, "omitempty") {
		t.Fatalf("optional count = %+v", byName["Count"])
	}
}
