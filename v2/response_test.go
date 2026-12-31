package v2

import "testing"

func TestSetQueryParam(t *testing.T) {
	got, err := setQueryParam("v2/droplets", "tag_name", "web")
	if err != nil {
		t.Fatal(err)
	}
	if got != "v2/droplets?tag_name=web" {
		t.Fatalf("got %q", got)
	}
	got, err = setQueryParam(got, "tag_name", "api")
	if err != nil {
		t.Fatal(err)
	}
	if got != "v2/droplets?tag_name=api" {
		t.Fatalf("replace got %q", got)
	}
}

func TestSetQueryParamList(t *testing.T) {
	got, err := setQueryParamList("v2/insights/metrics", "match", []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "v2/insights/metrics?match=a&match=b" {
		t.Fatalf("got %q", got)
	}
}
