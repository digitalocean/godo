package godo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDroplets_ListDroplets(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{
			"droplets": [
				{
					"id": 1
				},
				{
					"id": 2
				}
			],
			"meta": {
				"total": 2
			}
		}`)
	})

	droplets, resp, err := client.Droplets.List(ctx, nil)
	if err != nil {
		t.Errorf("Droplets.List returned error: %v", err)
	}

	expectedDroplets := []Droplet{{ID: 1}, {ID: 2}}
	if !reflect.DeepEqual(droplets, expectedDroplets) {
		t.Errorf("Droplets.List\nDroplets: got=%#v\nwant=%#v", droplets, expectedDroplets)
	}
	expectedMeta := &Meta{Total: 2}
	if !reflect.DeepEqual(resp.Meta, expectedMeta) {
		t.Errorf("Droplets.List\nMeta: got=%#v\nwant=%#v", resp.Meta, expectedMeta)
	}
}

func TestDroplets_ListDropletsWithGPUs(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if r.URL.Query().Get("type") != "gpus" {
			t.Errorf("Droplets.ListWithGPUs did not request with a type parameter")
		}
		fmt.Fprint(w, `{
			"droplets": [
				{
					"id": 1,
					"size": {
						"gpu_info": {
							"count": 1,
							"vram": {
								"amount": 8,
								"unit": "gib"
							},
							"model": "nvidia_tesla_v100"
						},
						"disk_info": [
							{
								"type": "local",
								"size": {
									"amount": 200,
									"unit": "gib"
								}
							},
							{
								"type": "scratch",
								"size": {
									"amount": 40960,
									"unit": "gib"
								}
							}
						]
					}
				}
			],
			"meta": {
				"total": 1
			}
		}`)
	})

	droplets, resp, err := client.Droplets.ListWithGPUs(ctx, nil)
	if err != nil {
		t.Errorf("Droplets.List returned error: %v", err)
	}

	expectedDroplets := []Droplet{
		{
			ID: 1,
			Size: &Size{
				GPUInfo: &GPUInfo{
					Count: 1,
					VRAM: &VRAM{
						Amount: 8,
						Unit:   "gib",
					},
					Model: "nvidia_tesla_v100",
				},
				DiskInfo: []DiskInfo{
					{
						Type: "local",
						Size: &DiskSize{
							Amount: 200,
							Unit:   "gib",
						},
					},
					{
						Type: "scratch",
						Size: &DiskSize{
							Amount: 40960,
							Unit:   "gib",
						},
					},
				},
			},
		},
	}
	if !reflect.DeepEqual(droplets, expectedDroplets) {
		t.Errorf("Droplets.List\nDroplets: got=%#v\nwant=%#v", droplets, expectedDroplets)
	}
	expectedMeta := &Meta{Total: 1}
	if !reflect.DeepEqual(resp.Meta, expectedMeta) {
		t.Errorf("Droplets.List\nMeta: got=%#v\nwant=%#v", resp.Meta, expectedMeta)
	}
}

func TestDroplets_ListDropletsByTag(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("tag_name") != "testing-1" {
			t.Errorf("Droplets.ListByTag did not request with a tag parameter")
		}

		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{
			"droplets": [
				{
					"id": 1
				},
				{
					"id": 2
				}
			],
			"meta": {
				"total": 2
			}
		}`)
	})

	droplets, resp, err := client.Droplets.ListByTag(ctx, "testing-1", nil)
	if err != nil {
		t.Errorf("Droplets.ListByTag returned error: %v", err)
	}

	expectedDroplets := []Droplet{{ID: 1}, {ID: 2}}
	if !reflect.DeepEqual(droplets, expectedDroplets) {
		t.Errorf("Droplets.ListByTag returned droplets %+v, expected %+v", droplets, expectedDroplets)
	}
	expectedMeta := &Meta{Total: 2}
	if !reflect.DeepEqual(resp.Meta, expectedMeta) {
		t.Errorf("Droplets.ListByTag returned meta %+v, expected %+v", resp.Meta, expectedMeta)
	}
}

func TestDroplets_ListDropletsByName(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets", func(w http.ResponseWriter, r *http.Request) {
		name := "testing"
		if r.URL.Query().Get("name") != name {
			t.Errorf("Droplets.ListByName request did not contain the 'name=%s' query parameter", name)
		}

		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{
			"droplets": [
				{
					"id": 1,
					"name": "testing"
				},
				{
					"id": 2,
					"name": "testing"
				}
			],
			"meta": {
				"total": 2
			}
		}`)
	})

	droplets, _, err := client.Droplets.ListByName(ctx, "testing", nil)
	if err != nil {
		t.Errorf("Droplets.ListByTag returned error: %v", err)
	}

	expected := []Droplet{{ID: 1, Name: "testing"}, {ID: 2, Name: "testing"}}
	if !reflect.DeepEqual(droplets, expected) {
		t.Errorf("Droplets.ListByTag returned droplets %+v, expected %+v", droplets, expected)
	}
}

func TestDroplets_ListDropletsMultiplePages(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)

		dr := dropletsRoot{
			Droplets: []Droplet{
				{ID: 1},
				{ID: 2},
			},
			Links: &Links{
				Pages: &Pages{Next: "http://example.com/v2/droplets/?page=2"},
			},
		}

		b, err := json.Marshal(dr)
		if err != nil {
			t.Fatal(err)
		}

		fmt.Fprint(w, string(b))
	})

	_, resp, err := client.Droplets.List(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}

	checkCurrentPage(t, resp, 1)
}

func TestDroplets_RetrievePageByNumber(t *testing.T) {
	setup()
	defer teardown()

	jBlob := `
	{
		"droplets": [{"id":1},{"id":2}],
		"links":{
			"pages":{
				"next":"http://example.com/v2/droplets/?page=3",
				"prev":"http://example.com/v2/droplets/?page=1",
				"last":"http://example.com/v2/droplets/?page=3",
				"first":"http://example.com/v2/droplets/?page=1"
			}
		}
	}`

	mux.HandleFunc("/v2/droplets", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, jBlob)
	})

	opt := &ListOptions{Page: 2}
	_, resp, err := client.Droplets.List(ctx, opt)
	if err != nil {
		t.Fatal(err)
	}

	checkCurrentPage(t, resp, 2)
}

func TestDroplets_GetDroplet(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets/12345", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{"droplet":{"id":12345,"vpc_uuid":"880b7f98-f062-404d-b33c-458d545696f6","subnet_uuid":"6b5c619c-359c-44ca-87e2-47e98170c01d"}}`)
	})

	droplets, _, err := client.Droplets.Get(ctx, 12345)
	if err != nil {
		t.Errorf("Droplet.Get returned error: %v", err)
	}

	expected := &Droplet{
		ID:         12345,
		VPCUUID:    "880b7f98-f062-404d-b33c-458d545696f6",
		SubnetUUID: "6b5c619c-359c-44ca-87e2-47e98170c01d",
	}
	if !reflect.DeepEqual(droplets, expected) {
		t.Errorf("Droplets.Get\n got=%#v\nwant=%#v", droplets, expected)
	}
}

func TestDroplets_Create(t *testing.T) {
	setup()
	defer teardown()

	createRequest := &DropletCreateRequest{
		Name:   "name",
		Region: "region",
		Size:   "size",
		Image: DropletCreateImage{
			ID: 1,
		},
		Volumes: []DropletCreateVolume{
			{ID: "hello-im-another-volume"},
			{Name: "should be ignored due to Name", ID: "aaa-111-bbb-222-ccc"},
		},
		Tags:       []string{"one", "two"},
		VPCUUID:    "880b7f98-f062-404d-b33c-458d545696f6",
		SubnetUUID: "6b5c619c-359c-44ca-87e2-47e98170c01d",
		Backups:    true,
		BackupPolicy: &DropletBackupPolicyRequest{
			Plan:    "weekly",
			Weekday: "MON",
			Hour:    PtrTo(0),
		},
	}

	mux.HandleFunc("/v2/droplets", func(w http.ResponseWriter, r *http.Request) {
		expected := map[string]interface{}{
			"name":               "name",
			"region":             "region",
			"size":               "size",
			"image":              float64(1),
			"ssh_keys":           nil,
			"ipv6":               false,
			"private_networking": false,
			"monitoring":         false,
			"volumes": []interface{}{
				map[string]interface{}{"id": "hello-im-another-volume"},
				map[string]interface{}{"id": "aaa-111-bbb-222-ccc"},
			},
			"tags":          []interface{}{"one", "two"},
			"vpc_uuid":      "880b7f98-f062-404d-b33c-458d545696f6",
			"subnet_uuid":   "6b5c619c-359c-44ca-87e2-47e98170c01d",
			"backups":       true,
			"backup_policy": map[string]interface{}{"plan": "weekly", "weekday": "MON", "hour": float64(0)},
		}
		jsonBlob := `
{
  "droplet": {
    "id": 1,
    "vpc_uuid": "880b7f98-f062-404d-b33c-458d545696f6",
    "subnet_uuid": "6b5c619c-359c-44ca-87e2-47e98170c01d"
  },
  "links": {
    "actions": [
      {
        "id": 1,
        "href": "http://example.com",
        "rel": "create"
      }
    ]
  }
}
`

		var v map[string]interface{}
		err := json.NewDecoder(r.Body).Decode(&v)
		if err != nil {
			t.Fatalf("decode json: %v", err)
		}

		if !reflect.DeepEqual(v, expected) {
			t.Errorf("Request body\n got=%#v\nwant=%#v", v, expected)
		}

		fmt.Fprintf(w, jsonBlob)
	})

	droplet, resp, err := client.Droplets.Create(ctx, createRequest)
	if err != nil {
		t.Errorf("Droplets.Create returned error: %v", err)
	}

	if id := droplet.ID; id != 1 {
		t.Errorf("expected id '%d', received '%d'", 1, id)
	}

	vpcid := "880b7f98-f062-404d-b33c-458d545696f6"
	if id := droplet.VPCUUID; id != vpcid {
		t.Errorf("expected VPC uuid '%s', received '%s'", vpcid, id)
	}

	subnetid := "6b5c619c-359c-44ca-87e2-47e98170c01d"
	if id := droplet.SubnetUUID; id != subnetid {
		t.Errorf("expected subnet uuid '%s', received '%s'", subnetid, id)
	}

	if a := resp.Links.Actions[0]; a.ID != 1 {
		t.Errorf("expected action id '%d', received '%d'", 1, a.ID)
	}
}

func TestDroplets_CreateWithGPUPartitionMode(t *testing.T) {
	setup()
	defer teardown()

	createRequest := &DropletCreateRequest{
		Name:             "name",
		Region:           "region",
		Size:             "gpu-mi350x1-288gb",
		Image:            DropletCreateImage{ID: 1},
		GPUPartitionMode: GPUPartitionModeDPXNPS2,
	}

	mux.HandleFunc("/v2/droplets", func(w http.ResponseWriter, r *http.Request) {
		expected := map[string]interface{}{
			"name":               "name",
			"region":             "region",
			"size":               "gpu-mi350x1-288gb",
			"image":              float64(1),
			"ssh_keys":           nil,
			"backups":            false,
			"ipv6":               false,
			"private_networking": false,
			"monitoring":         false,
			"tags":               nil,
			"gpu_partition_mode": "PARTITION_MODE_DPX_NPS2",
		}
		jsonBlob := `
{
  "droplet": {
    "id": 1,
    "gpu_partition_mode": "PARTITION_MODE_DPX_NPS2"
  }
}
`

		var v map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
			t.Fatalf("decode json: %v", err)
		}

		if !reflect.DeepEqual(v, expected) {
			t.Errorf("Request body\n got=%#v\nwant=%#v", v, expected)
		}

		fmt.Fprint(w, jsonBlob)
	})

	droplet, _, err := client.Droplets.Create(ctx, createRequest)
	if err != nil {
		t.Errorf("Droplets.Create returned error: %v", err)
	}

	if mode := droplet.GPUPartitionMode; mode != GPUPartitionModeDPXNPS2 {
		t.Errorf("expected gpu_partition_mode '%s', received '%s'", GPUPartitionModeDPXNPS2, mode)
	}
}

// TestDroplets_GetGPUPartitionModeAbsent covers the v1 read-back case: when the
// API response omits gpu_partition_mode, godo decodes it to the empty string
// (GET read-back is out of scope for v1).
func TestDroplets_GetGPUPartitionModeAbsent(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets/12345", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{"droplet":{"id":12345,"size_slug":"gpu-mi350x8-2304gb"}}`)
	})

	droplet, _, err := client.Droplets.Get(ctx, 12345)
	if err != nil {
		t.Errorf("Droplet.Get returned error: %v", err)
	}

	if droplet.GPUPartitionMode != "" {
		t.Errorf("expected empty gpu_partition_mode when absent, received %q", droplet.GPUPartitionMode)
	}
}

func TestDroplets_CreateWithUsageBasedBackupPolicy(t *testing.T) {
	setup()
	defer teardown()

	createRequest := &DropletCreateRequest{
		Name:   "name",
		Region: "region",
		Size:   "size",
		Image: DropletCreateImage{
			ID: 1,
		},
		Backups: true,
		BackupPolicy: &DropletBackupPolicyRequest{
			Plan:                "intra_daily_4h",
			Hour:                PtrTo(0),
			WindowLengthHours:   4,
			RetentionPeriodDays: 7,
		},
	}

	mux.HandleFunc("/v2/droplets", func(w http.ResponseWriter, r *http.Request) {
		expected := map[string]interface{}{
			"name":               "name",
			"region":             "region",
			"size":               "size",
			"image":              float64(1),
			"ssh_keys":           nil,
			"backups":            true,
			"ipv6":               false,
			"private_networking": false,
			"monitoring":         false,
			"tags":               nil,
			"backup_policy": map[string]interface{}{
				"plan":                  "intra_daily_4h",
				"hour":                  float64(0),
				"window_length_hours":   float64(4),
				"retention_period_days": float64(7),
			},
		}
		jsonBlob := `
{
  "droplet": {
    "id": 1
  },
  "links": {
    "actions": [
      {
        "id": 1,
        "href": "http://example.com",
        "rel": "create"
      }
    ]
  }
}
`

		var v map[string]interface{}
		err := json.NewDecoder(r.Body).Decode(&v)
		if err != nil {
			t.Fatalf("decode json: %v", err)
		}

		if !reflect.DeepEqual(v, expected) {
			t.Errorf("Request body\n got=%#v\nwant=%#v", v, expected)
		}

		fmt.Fprintf(w, jsonBlob)
	})

	droplet, resp, err := client.Droplets.Create(ctx, createRequest)
	if err != nil {
		t.Errorf("Droplets.Create returned error: %v", err)
	}

	if id := droplet.ID; id != 1 {
		t.Errorf("expected id '%d', received '%d'", 1, id)
	}

	if a := resp.Links.Actions[0]; a.ID != 1 {
		t.Errorf("expected action id '%d', received '%d'", 1, a.ID)
	}
}

func TestDroplets_CreateWithoutDropletAgent(t *testing.T) {
	setup()
	defer teardown()

	boolVal := false
	createRequest := &DropletCreateRequest{
		Name:   "name",
		Region: "region",
		Size:   "size",
		Image: DropletCreateImage{
			ID: 1,
		},
		Volumes: []DropletCreateVolume{
			{ID: "hello-im-another-volume"},
			{Name: "should be ignored due to Name", ID: "aaa-111-bbb-222-ccc"},
		},
		Tags:             []string{"one", "two"},
		VPCUUID:          "880b7f98-f062-404d-b33c-458d545696f6",
		WithDropletAgent: &boolVal,
	}

	mux.HandleFunc("/v2/droplets", func(w http.ResponseWriter, r *http.Request) {
		expected := map[string]interface{}{
			"name":               "name",
			"region":             "region",
			"size":               "size",
			"image":              float64(1),
			"ssh_keys":           nil,
			"backups":            false,
			"ipv6":               false,
			"private_networking": false,
			"monitoring":         false,
			"volumes": []interface{}{
				map[string]interface{}{"id": "hello-im-another-volume"},
				map[string]interface{}{"id": "aaa-111-bbb-222-ccc"},
			},
			"tags":               []interface{}{"one", "two"},
			"vpc_uuid":           "880b7f98-f062-404d-b33c-458d545696f6",
			"with_droplet_agent": false,
		}
		jsonBlob := `
{
  "droplet": {
    "id": 1,
    "vpc_uuid": "880b7f98-f062-404d-b33c-458d545696f6"
  },
  "links": {
    "actions": [
      {
        "id": 1,
        "href": "http://example.com",
        "rel": "create"
      }
    ]
  }
}
`

		var v map[string]interface{}
		err := json.NewDecoder(r.Body).Decode(&v)
		if err != nil {
			t.Fatalf("decode json: %v", err)
		}

		if !reflect.DeepEqual(v, expected) {
			t.Errorf("Request body\n got=%#v\nwant=%#v", v, expected)
		}

		fmt.Fprintf(w, jsonBlob)
	})

	droplet, resp, err := client.Droplets.Create(ctx, createRequest)
	if err != nil {
		t.Errorf("Droplets.Create returned error: %v", err)
	}

	if id := droplet.ID; id != 1 {
		t.Errorf("expected id '%d', received '%d'", 1, id)
	}

	vpcid := "880b7f98-f062-404d-b33c-458d545696f6"
	if id := droplet.VPCUUID; id != vpcid {
		t.Errorf("expected VPC uuid '%s', received '%s'", vpcid, id)
	}

	if a := resp.Links.Actions[0]; a.ID != 1 {
		t.Errorf("expected action id '%d', received '%d'", 1, a.ID)
	}
}

func TestDroplets_WithDropletAgentJsonMarshal(t *testing.T) {
	boolF := false
	boolT := true
	tests := []struct {
		in   *DropletCreateRequest
		want string
	}{
		{
			in:   &DropletCreateRequest{Name: "foo", WithDropletAgent: &boolF},
			want: `{"name":"foo","region":"","size":"","image":0,"ssh_keys":null,"backups":false,"ipv6":false,"private_networking":false,"monitoring":false,"tags":null,"with_droplet_agent":false}`,
		},
		{
			in:   &DropletCreateRequest{Name: "foo", WithDropletAgent: &boolT},
			want: `{"name":"foo","region":"","size":"","image":0,"ssh_keys":null,"backups":false,"ipv6":false,"private_networking":false,"monitoring":false,"tags":null,"with_droplet_agent":true}`,
		},
		{
			in:   &DropletCreateRequest{Name: "foo"},
			want: `{"name":"foo","region":"","size":"","image":0,"ssh_keys":null,"backups":false,"ipv6":false,"private_networking":false,"monitoring":false,"tags":null}`,
		},
	}

	for _, tt := range tests {
		got, err := json.Marshal(tt.in)
		if err != nil {
			t.Fatalf("error: %v", err)
		}
		if !reflect.DeepEqual(tt.want, string(got)) {
			t.Errorf("expected: %v, got: %v", tt.want, string(got))
		}
	}
}

func TestDroplets_CreateWithDisabledPublicNetworking(t *testing.T) {
	setup()
	defer teardown()

	falseVal := false

	createRequest := &DropletCreateRequest{
		Name:   "name",
		Region: "region",
		Size:   "size",
		Image: DropletCreateImage{
			ID: 1,
		},
		Volumes: []DropletCreateVolume{
			{ID: "hello-im-another-volume"},
			{Name: "should be ignored due to Name", ID: "aaa-111-bbb-222-ccc"},
		},
		Tags:             []string{"one", "two"},
		VPCUUID:          "880b7f98-f062-404d-b33c-458d545696f6",
		PublicNetworking: &falseVal,
	}

	mux.HandleFunc("/v2/droplets", func(w http.ResponseWriter, r *http.Request) {
		expected := map[string]interface{}{
			"name":               "name",
			"region":             "region",
			"size":               "size",
			"image":              float64(1),
			"ssh_keys":           nil,
			"backups":            false,
			"ipv6":               false,
			"private_networking": false,
			"monitoring":         false,
			"volumes": []interface{}{
				map[string]interface{}{"id": "hello-im-another-volume"},
				map[string]interface{}{"id": "aaa-111-bbb-222-ccc"},
			},
			"tags":              []interface{}{"one", "two"},
			"vpc_uuid":          "880b7f98-f062-404d-b33c-458d545696f6",
			"public_networking": false,
		}
		jsonBlob := `
{
  "droplet": {
    "id": 1,
    "vpc_uuid": "880b7f98-f062-404d-b33c-458d545696f6"
  },
  "links": {
    "actions": [
      {
        "id": 1,
        "href": "http://example.com",
        "rel": "create"
      }
    ]
  }
}
`

		var v map[string]interface{}
		err := json.NewDecoder(r.Body).Decode(&v)
		if err != nil {
			t.Fatalf("decode json: %v", err)
		}

		if !reflect.DeepEqual(v, expected) {
			t.Errorf("Request body\n got=%#v\nwant=%#v", v, expected)
		}

		fmt.Fprintf(w, jsonBlob)
	})

	droplet, _, err := client.Droplets.Create(ctx, createRequest)
	if err != nil {
		t.Errorf("Droplets.Create returned error: %v", err)
	}

	if id := droplet.ID; id != 1 {
		t.Errorf("expected id '%d', received '%d'", 1, id)
	}
}

func TestDroplets_CreateMultiple(t *testing.T) {
	setup()
	defer teardown()

	createRequest := &DropletMultiCreateRequest{
		Names:  []string{"name1", "name2"},
		Region: "region",
		Size:   "size",
		Image: DropletCreateImage{
			ID: 1,
		},
		Tags:       []string{"one", "two"},
		VPCUUID:    "880b7f98-f062-404d-b33c-458d545696f6",
		SubnetUUID: "6b5c619c-359c-44ca-87e2-47e98170c01d",
	}

	mux.HandleFunc("/v2/droplets", func(w http.ResponseWriter, r *http.Request) {
		expected := map[string]interface{}{
			"names":              []interface{}{"name1", "name2"},
			"region":             "region",
			"size":               "size",
			"image":              float64(1),
			"ssh_keys":           nil,
			"backups":            false,
			"ipv6":               false,
			"private_networking": false,
			"monitoring":         false,
			"tags":               []interface{}{"one", "two"},
			"vpc_uuid":           "880b7f98-f062-404d-b33c-458d545696f6",
			"subnet_uuid":        "6b5c619c-359c-44ca-87e2-47e98170c01d",
		}
		jsonBlob := `
{
  "droplets": [
    {
      "id": 1,
	  "vpc_uuid": "880b7f98-f062-404d-b33c-458d545696f6",
	  "subnet_uuid": "6b5c619c-359c-44ca-87e2-47e98170c01d"
    },
    {
      "id": 2,
	  "vpc_uuid": "880b7f98-f062-404d-b33c-458d545696f6",
	  "subnet_uuid": "6b5c619c-359c-44ca-87e2-47e98170c01d"
    }
  ],
  "links": {
    "actions": [
      {
        "id": 1,
        "href": "http://example.com",
        "rel": "multiple_create"
      }
    ]
  }
}
`

		var v map[string]interface{}
		err := json.NewDecoder(r.Body).Decode(&v)
		if err != nil {
			t.Fatalf("decode json: %v", err)
		}

		if !reflect.DeepEqual(v, expected) {
			t.Errorf("Request body = %#v, expected %#v", v, expected)
		}

		fmt.Fprintf(w, jsonBlob)
	})

	droplets, resp, err := client.Droplets.CreateMultiple(ctx, createRequest)
	if err != nil {
		t.Errorf("Droplets.CreateMultiple returned error: %v", err)
	}

	if id := droplets[0].ID; id != 1 {
		t.Errorf("expected id '%d', received '%d'", 1, id)
	}
	if id := droplets[1].ID; id != 2 {
		t.Errorf("expected id '%d', received '%d'", 2, id)
	}

	vpcid := "880b7f98-f062-404d-b33c-458d545696f6"
	if id := droplets[0].VPCUUID; id != vpcid {
		t.Errorf("expected VPC uuid '%s', received '%s'", vpcid, id)
	}
	if id := droplets[1].VPCUUID; id != vpcid {
		t.Errorf("expected VPC uuid '%s', received '%s'", vpcid, id)
	}

	subnetid := "6b5c619c-359c-44ca-87e2-47e98170c01d"
	if id := droplets[0].SubnetUUID; id != subnetid {
		t.Errorf("expected subnet uuid '%s', received '%s'", subnetid, id)
	}
	if id := droplets[1].SubnetUUID; id != subnetid {
		t.Errorf("expected subnet uuid '%s', received '%s'", subnetid, id)
	}

	if a := resp.Links.Actions[0]; a.ID != 1 {
		t.Errorf("expected action id '%d', received '%d'", 1, a.ID)
	}
}

func TestDroplets_CreateMultipleWithUsageBasedBackupPolicy(t *testing.T) {
	setup()
	defer teardown()

	createRequest := &DropletMultiCreateRequest{
		Names:  []string{"name1", "name2"},
		Region: "region",
		Size:   "size",
		Image: DropletCreateImage{
			ID: 1,
		},
		Backups: true,
		BackupPolicy: &DropletBackupPolicyRequest{
			Plan:                "intra_daily_4h",
			Hour:                PtrTo(0),
			WindowLengthHours:   4,
			RetentionPeriodDays: 7,
		},
	}

	mux.HandleFunc("/v2/droplets", func(w http.ResponseWriter, r *http.Request) {
		expected := map[string]interface{}{
			"names":              []interface{}{"name1", "name2"},
			"region":             "region",
			"size":               "size",
			"image":              float64(1),
			"ssh_keys":           nil,
			"backups":            true,
			"ipv6":               false,
			"private_networking": false,
			"monitoring":         false,
			"tags":               nil,
			"backup_policy": map[string]interface{}{
				"plan":                  "intra_daily_4h",
				"hour":                  float64(0),
				"window_length_hours":   float64(4),
				"retention_period_days": float64(7),
			},
		}
		jsonBlob := `
{
  "droplets": [
    {
      "id": 1
    },
    {
      "id": 2
    }
  ],
  "links": {
    "actions": [
      {
        "id": 1,
        "href": "http://example.com",
        "rel": "multiple_create"
      }
    ]
  }
}
`

		var v map[string]interface{}
		err := json.NewDecoder(r.Body).Decode(&v)
		if err != nil {
			t.Fatalf("decode json: %v", err)
		}

		if !reflect.DeepEqual(v, expected) {
			t.Errorf("Request body = %#v, expected %#v", v, expected)
		}

		fmt.Fprintf(w, jsonBlob)
	})

	droplets, resp, err := client.Droplets.CreateMultiple(ctx, createRequest)
	if err != nil {
		t.Errorf("Droplets.CreateMultiple returned error: %v", err)
	}

	if id := droplets[0].ID; id != 1 {
		t.Errorf("expected id '%d', received '%d'", 1, id)
	}
	if id := droplets[1].ID; id != 2 {
		t.Errorf("expected id '%d', received '%d'", 2, id)
	}

	if a := resp.Links.Actions[0]; a.ID != 1 {
		t.Errorf("expected action id '%d', received '%d'", 1, a.ID)
	}
}

func TestDroplets_Destroy(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets/12345", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodDelete)
	})

	_, err := client.Droplets.Delete(ctx, 12345)
	if err != nil {
		t.Errorf("Droplet.Delete returned error: %v", err)
	}
}

func TestDroplets_DestroyByTag(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("tag_name") != "testing-1" {
			t.Errorf("Droplets.DeleteByTag did not request with a tag parameter")
		}

		testMethod(t, r, http.MethodDelete)
	})

	_, err := client.Droplets.DeleteByTag(ctx, "testing-1")
	if err != nil {
		t.Errorf("Droplet.Delete returned error: %v", err)
	}
}

func TestDroplets_Kernels(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets/12345/kernels", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{
			"kernels": [
				{
					"id": 1
				},
				{
					"id": 2
				}
			],
			"meta": {
				"total": 2
			}
		}`)
	})

	opt := &ListOptions{Page: 2}
	kernels, resp, err := client.Droplets.Kernels(ctx, 12345, opt)
	if err != nil {
		t.Errorf("Droplets.Kernels returned error: %v", err)
	}

	expectedKernels := []Kernel{{ID: 1}, {ID: 2}}
	if !reflect.DeepEqual(kernels, expectedKernels) {
		t.Errorf("Droplets.Kernels\nKernels got=%#v\nwant=%#v", kernels, expectedKernels)
	}
	expectedMeta := &Meta{Total: 2}
	if !reflect.DeepEqual(resp.Meta, expectedMeta) {
		t.Errorf("Droplets.Kernels\nMeta: got=%#v\nwant=%#v", resp.Meta, expectedMeta)
	}
}

func TestDroplets_ListPendingReclaim(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/reports/droplet_pending_reclaim", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		testFormValues(t, r, values{"page": "2"})
		fmt.Fprint(w, `{
			"pending_reclaim": [
				{
					"droplet_id": 12345,
					"estimated_reclaim_at": "2026-12-09T18:30:00Z"
				}
			],
			"links": {},
			"meta": {
				"total": 1
			}
		}`)
	})

	opt := &ListOptions{Page: 2}
	reclaims, resp, err := client.Droplets.ListPendingReclaim(ctx, opt)
	if err != nil {
		t.Errorf("Droplets.ListPendingReclaim returned error: %v", err)
	}

	expectedReclaims := []DropletPendingReclaim{{
		DropletID:          12345,
		EstimatedReclaimAt: time.Date(2026, 12, 9, 18, 30, 0, 0, time.UTC),
	}}
	if !reflect.DeepEqual(reclaims, expectedReclaims) {
		t.Errorf("Droplets.ListPendingReclaim\nReclaims got=%#v\nwant=%#v", reclaims, expectedReclaims)
	}
	expectedMeta := &Meta{Total: 1}
	if !reflect.DeepEqual(resp.Meta, expectedMeta) {
		t.Errorf("Droplets.ListPendingReclaim\nMeta: got=%#v\nwant=%#v", resp.Meta, expectedMeta)
	}
}

func TestDroplets_Snapshots(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets/12345/snapshots", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{
			"snapshots": [
				{
					"id": 1
				},
				{
					"id": 2
				}
			],
			"meta": {
				"total": 2
			}
		}`)
	})

	opt := &ListOptions{Page: 2}
	snapshots, resp, err := client.Droplets.Snapshots(ctx, 12345, opt)
	if err != nil {
		t.Errorf("Droplets.Snapshots returned error: %v", err)
	}

	expectedSnapshots := []Image{{ID: 1}, {ID: 2}}
	if !reflect.DeepEqual(snapshots, expectedSnapshots) {
		t.Errorf("Droplets.Snapshots\nSnapshots got=%#v\nwant=%#v", snapshots, expectedSnapshots)
	}
	expectedMeta := &Meta{Total: 2}
	if !reflect.DeepEqual(resp.Meta, expectedMeta) {
		t.Errorf("Droplets.Snapshots\nMeta: got=%#v\nwant=%#v", resp.Meta, expectedMeta)
	}
}

func TestDroplets_Backups(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets/12345/backups", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{
			"backups": [
				{
					"id": 1
				},
				{
					"id": 2
				}
			],
			"meta": {
				"total": 2
			}
		}`)
	})

	opt := &ListOptions{Page: 2}
	backups, resp, err := client.Droplets.Backups(ctx, 12345, opt)
	if err != nil {
		t.Errorf("Droplets.Backups returned error: %v", err)
	}

	expectedBackups := []Image{{ID: 1}, {ID: 2}}
	if !reflect.DeepEqual(backups, expectedBackups) {
		t.Errorf("Droplets.Backups\nBackups got=%#v\nwant=%#v", backups, expectedBackups)
	}
	expectedMeta := &Meta{Total: 2}
	if !reflect.DeepEqual(resp.Meta, expectedMeta) {
		t.Errorf("Droplets.Backups\nMeta: got=%#v\nwant=%#v", resp.Meta, expectedMeta)
	}
}

func TestDroplets_Actions(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets/12345/actions", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{
			"actions": [
				{
					"id": 1
				},
				{
					"id": 2
				}
			],
			"meta": {
				"total": 2
			}
		}`)
	})

	opt := &ListOptions{Page: 2}
	actions, resp, err := client.Droplets.Actions(ctx, 12345, opt)
	if err != nil {
		t.Errorf("Droplets.Actions returned error: %v", err)
	}

	expectedActions := []Action{{ID: 1}, {ID: 2}}
	if !reflect.DeepEqual(actions, expectedActions) {
		t.Errorf("Droplets.Actions\nActions got=%#v\nwant=%#v", actions, expectedActions)
	}
	expectedMeta := &Meta{Total: 2}
	if !reflect.DeepEqual(resp.Meta, expectedMeta) {
		t.Errorf("Droplets.Actions\nMeta: got=%#v\nwant=%#v", resp.Meta, expectedMeta)
	}
}

func TestDroplets_Neighbors(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets/12345/neighbors", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{"droplets": [{"id":1},{"id":2}]}`)
	})

	neighbors, _, err := client.Droplets.Neighbors(ctx, 12345)
	if err != nil {
		t.Errorf("Droplets.Neighbors returned error: %v", err)
	}

	expected := []Droplet{{ID: 1}, {ID: 2}}
	if !reflect.DeepEqual(neighbors, expected) {
		t.Errorf("Droplets.Neighbors\n got=%#v\nwant=%#v", neighbors, expected)
	}
}

func TestNetworkV4_String(t *testing.T) {
	network := &NetworkV4{
		IPAddress: "192.168.1.2",
		Netmask:   "255.255.255.0",
		Gateway:   "192.168.1.1",
	}

	stringified := network.String()
	expected := `godo.NetworkV4{IPAddress:"192.168.1.2", Netmask:"255.255.255.0", Gateway:"192.168.1.1", Type:""}`
	if expected != stringified {
		t.Errorf("NetworkV4.String\n got=%#v\nwant=%#v", stringified, expected)
	}

}

func TestNetworkV6_String(t *testing.T) {
	network := &NetworkV6{
		IPAddress: "2604:A880:0800:0010:0000:0000:02DD:4001",
		Netmask:   64,
		Gateway:   "2604:A880:0800:0010:0000:0000:0000:0001",
	}
	stringified := network.String()
	expected := `godo.NetworkV6{IPAddress:"2604:A880:0800:0010:0000:0000:02DD:4001", Netmask:64, Gateway:"2604:A880:0800:0010:0000:0000:0000:0001", Type:""}`
	if expected != stringified {
		t.Errorf("NetworkV6.String\n got=%#v\nwant=%#v", stringified, expected)
	}
}

func TestDroplets_IPMethods(t *testing.T) {
	var d Droplet

	ipv6 := "1000:1000:1000:1000:0000:0000:004D:B001"

	d.Networks = &Networks{
		V4: []NetworkV4{
			{IPAddress: "192.168.0.1", Type: "public"},
			{IPAddress: "10.0.0.1", Type: "private"},
		},
		V6: []NetworkV6{
			{IPAddress: ipv6, Type: "public"},
		},
	}

	ip, err := d.PublicIPv4()
	if err != nil {
		t.Errorf("unknown error")
	}

	if got, expected := ip, "192.168.0.1"; got != expected {
		t.Errorf("Droplet.PublicIPv4 returned %s; expected %s", got, expected)
	}

	ip, err = d.PrivateIPv4()
	if err != nil {
		t.Errorf("unknown error")
	}

	if got, expected := ip, "10.0.0.1"; got != expected {
		t.Errorf("Droplet.PrivateIPv4 returned %s; expected %s", got, expected)
	}

	ip, err = d.PublicIPv6()
	if err != nil {
		t.Errorf("unknown error")
	}

	if got, expected := ip, ipv6; got != expected {
		t.Errorf("Droplet.PublicIPv6 returned %s; expected %s", got, expected)
	}
}

func TestDroplets_GetBackupPolicy(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/droplets/12345/backups/policy", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{
				"policy": {
					"droplet_id": 12345,
					"backup_enabled": true,
					"backup_policy": {
					"plan": "weekly",
					"weekday": "SUN",
					"hour": 0,
					"window_length_hours": 4,
					"retention_period_days": 28
					},
					"next_backup_window": {
						"start": "2021-01-01T00:00:00Z",
						"end": "2021-01-01T00:00:00Z"
					}
				}
			}`)
	})

	policy, _, err := client.Droplets.GetBackupPolicy(ctx, 12345)
	if err != nil {
		t.Errorf("Droplets.GetBackupPolicy returned error: %v", err)
	}

	pt, err := time.Parse(time.RFC3339, "2021-01-01T00:00:00Z")
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	expected := &DropletBackupPolicy{
		DropletID:     12345,
		BackupEnabled: true,
		BackupPolicy: &DropletBackupPolicyConfig{
			Plan:                "weekly",
			Weekday:             "SUN",
			Hour:                0,
			WindowLengthHours:   4,
			RetentionPeriodDays: 28,
		},
		NextBackupWindow: &BackupWindow{
			Start: &Timestamp{Time: pt},
			End:   &Timestamp{Time: pt},
		},
	}
	if !reflect.DeepEqual(policy, expected) {
		t.Errorf("Droplets.GetBackupPolicy\n got=%#v\nwant=%#v", policy, expected)
	}
}

func TestDroplets_ListBackupPolicies(t *testing.T) {
	setup()
	defer teardown()

	ctx := context.Background()
	policyID := 123
	pt, err := time.Parse(time.RFC3339, "2021-01-01T00:00:00Z")
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	testBackupPolicy := DropletBackupPolicy{
		DropletID:     12345,
		BackupEnabled: true,
		BackupPolicy: &DropletBackupPolicyConfig{
			Plan:                "weekly",
			Weekday:             "SUN",
			Hour:                0,
			WindowLengthHours:   4,
			RetentionPeriodDays: 28,
		},
		NextBackupWindow: &BackupWindow{
			Start: &Timestamp{Time: pt},
			End:   &Timestamp{Time: pt},
		},
	}

	mux.HandleFunc("/v2/droplets/backups/policies", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)

		json.NewEncoder(w).Encode(&dropletBackupPoliciesRoot{
			DropletBackupPolicies: map[int]*DropletBackupPolicy{policyID: &testBackupPolicy},
			Meta:                  &Meta{Total: 1},
			Links:                 &Links{},
		})
	})

	policies, _, err := client.Droplets.ListBackupPolicies(ctx, &ListOptions{Page: 1})
	require.NoError(t, err)
	assert.Equal(t, map[int]*DropletBackupPolicy{policyID: &testBackupPolicy}, policies)
}

func TestDroplets_ListSupportedBackupPolicies(t *testing.T) {
	setup()
	defer teardown()

	ctx := context.Background()
	testSupportedBackupPolicy := SupportedBackupPolicy{
		Name:                 "weekly",
		PossibleWindowStarts: []int{0, 4, 8, 12, 16, 20},
		WindowLengthHours:    4,
		RetentionPeriodDays:  28,
		PossibleDays:         []string{"SUN", "MON", "TUE", "WED", "THU", "FRI", "SAT"},
	}

	mux.HandleFunc("/v2/droplets/backups/supported_policies", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)

		json.NewEncoder(w).Encode(&dropletSupportedBackupPoliciesRoot{SupportedBackupPolicies: []*SupportedBackupPolicy{&testSupportedBackupPolicy}})
	})

	policies, _, err := client.Droplets.ListSupportedBackupPolicies(ctx)
	require.NoError(t, err)
	assert.Equal(t, []*SupportedBackupPolicy{&testSupportedBackupPolicy}, policies)
}

func TestDroplets_ListAssociatedResourcesForDeletion(t *testing.T) {
	setup()
	defer teardown()

	ctx := context.Background()

	expectedResources := &DropletAssociatedResources{
		ReservedIPs: []*DropletAssociatedResource{
			{
				ID:   "6186916",
				Name: "45.55.96.47",
				Cost: "4.00",
			},
		},
		FloatingIPs: []*DropletAssociatedResource{
			{
				ID:   "6186916",
				Name: "45.55.96.47",
				Cost: "4.00",
			},
		},
		Snapshots: []*DropletAssociatedResource{
			{
				ID:   "61486916",
				Name: "ubuntu-s-1vcpu-1gb-nyc1-01-1585758823330",
				Cost: "0.05",
			},
		},
		Volumes: []*DropletAssociatedResource{
			{
				ID:   "ba49449a-7435-11ea-b89e-0a58ac14480f",
				Name: "volume-nyc1-01",
				Cost: "10.00",
			},
		},
		VolumeSnapshots: []*DropletAssociatedResource{
			{
				ID:   "edb0478d-7436-11ea-86e6-0a58ac144b91",
				Name: "volume-nyc1-01-1585758983629",
				Cost: "0.04",
			},
		},
	}

	jBlob := `{
		"reserved_ips": [
			{
				"id": "6186916",
				"name": "45.55.96.47",
				"cost": "4.00"
			}
		],
		"floating_ips": [
			{
				"id": "6186916",
				"name": "45.55.96.47",
				"cost": "4.00"
			}
		],
		"snapshots": [
			{
				"id": "61486916",
				"name": "ubuntu-s-1vcpu-1gb-nyc1-01-1585758823330",
				"cost": "0.05"
			}
		],
		"volumes": [
			{
				"id": "ba49449a-7435-11ea-b89e-0a58ac14480f",
				"name": "volume-nyc1-01",
				"cost": "10.00"
			}
		],
		"volume_snapshots": [
			{
				"id": "edb0478d-7436-11ea-86e6-0a58ac144b91",
				"name": "volume-nyc1-01-1585758983629",
				"cost": "0.04"
			}
		]
	}`

	mux.HandleFunc("/v2/droplets/12345/destroy_with_associated_resources", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, jBlob)
	})

	resources, _, err := client.Droplets.ListAssociatedResourcesForDeletion(ctx, 12345)
	require.NoError(t, err)
	require.Equal(t, expectedResources, resources)
}
