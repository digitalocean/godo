package godo

import (
	"fmt"
	"net/http"
	"reflect"
	"testing"
)

func TestAccountGet(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/account", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)

		response := `
		{ "account": {
			"droplet_limit": 25,
			"floating_ip_limit": 25,
			"reserved_ip_limit": 25,
			"volume_limit": 22,
			"email": "sammy@digitalocean.com",
			"name": "Sammy the Shark",
			"uuid": "b6fr89dbf6d9156cace5f3c78dc9851d957381ef",
			"email_verified": true
			}
		}`

		fmt.Fprint(w, response)
	})

	acct, _, err := client.Account.Get(ctx)
	if err != nil {
		t.Errorf("Account.Get returned error: %v", err)
	}

	expected := &Account{
		DropletLimit:    25,
		FloatingIPLimit: 25,
		ReservedIPLimit: 25,
		Email:           "sammy@digitalocean.com",
		Name:            "Sammy the Shark",
		UUID:            "b6fr89dbf6d9156cace5f3c78dc9851d957381ef",
		EmailVerified:   true,
		VolumeLimit:     22,
	}
	if !reflect.DeepEqual(acct, expected) {
		t.Errorf("Account.Get returned %+v, expected %+v", acct, expected)
	}
}

func TestAccountString(t *testing.T) {
	acct := &Account{
		DropletLimit:    25,
		FloatingIPLimit: 25,
		ReservedIPLimit: 25,
		VolumeLimit:     22,
		Email:           "sammy@digitalocean.com",
		Name:            "Sammy the Shark",
		UUID:            "b6fr89dbf6d9156cace5f3c78dc9851d957381ef",
		EmailVerified:   true,
		Status:          "active",
		StatusMessage:   "message",
	}

	stringified := acct.String()
	expected := `godo.Account{DropletLimit:25, FloatingIPLimit:25, ReservedIPLimit:25, VolumeLimit:22, Email:"sammy@digitalocean.com", Name:"Sammy the Shark", UUID:"b6fr89dbf6d9156cace5f3c78dc9851d957381ef", EmailVerified:true, Status:"active", StatusMessage:"message", IsTrial:false}`
	if expected != stringified {
		t.Errorf("\n     got %+v\nexpected %+v", stringified, expected)
	}

}

func TestAccountGetWithTeam(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/account", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)

		response := `
		{ "account": {
			"droplet_limit": 25,
			"floating_ip_limit": 25,
			"volume_limit": 22,
			"email": "sammy@digitalocean.com",
			"name": "Sammy the Shark",
			"uuid": "b6fr89dbf6d9156cace5f3c78dc9851d957381ef",
			"email_verified": true,
			"is_trial": true,
			"team": {
				"name": "My Team",
				"uuid": "b6fr89dbf6d9156cace5f3c78dc9851d957381ef"
			}
			}
		}`

		fmt.Fprint(w, response)
	})

	acct, _, err := client.Account.Get(ctx)
	if err != nil {
		t.Errorf("Account.Get returned error: %v", err)
	}

	expected := &Account{
		DropletLimit:    25,
		FloatingIPLimit: 25,
		Email:           "sammy@digitalocean.com",
		Name:            "Sammy the Shark",
		UUID:            "b6fr89dbf6d9156cace5f3c78dc9851d957381ef",
		EmailVerified:   true,
		VolumeLimit:     22,
		IsTrial:         true,
		Team: &TeamInfo{
			Name: "My Team",
			UUID: "b6fr89dbf6d9156cace5f3c78dc9851d957381ef",
		},
	}
	if !reflect.DeepEqual(acct, expected) {
		t.Errorf("Account.Get returned %+v, expected %+v", acct, expected)
	}
}

func TestAccountStringWithTeam(t *testing.T) {
	acct := &Account{
		DropletLimit:    25,
		FloatingIPLimit: 25,
		ReservedIPLimit: 25,
		VolumeLimit:     22,
		Email:           "sammy@digitalocean.com",
		Name:            "Sammy the Shark",
		UUID:            "b6fr89dbf6d9156cace5f3c78dc9851d957381ef",
		EmailVerified:   true,
		Status:          "active",
		StatusMessage:   "message",
		IsTrial:         true,
		Team: &TeamInfo{
			Name: "My Team",
			UUID: "b6fr89dbf6d9156cace5f3c78dc9851d957381ef",
		},
	}

	stringified := acct.String()
	expected := `godo.Account{DropletLimit:25, FloatingIPLimit:25, ReservedIPLimit:25, VolumeLimit:22, Email:"sammy@digitalocean.com", Name:"Sammy the Shark", UUID:"b6fr89dbf6d9156cace5f3c78dc9851d957381ef", EmailVerified:true, Status:"active", StatusMessage:"message", IsTrial:true, Team:godo.TeamInfo{Name:"My Team", UUID:"b6fr89dbf6d9156cace5f3c78dc9851d957381ef"}}`
	if expected != stringified {
		t.Errorf("\n     got %+v\nexpected %+v", stringified, expected)
	}

}

func TestAccountResourceLimits(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/account/resource_limits", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)

		response := `{
			"resource_limits": [
				{
					"product": "droplet",
					"resource": "droplet_count",
					"limit": "25",
					"unit": "count"
				},
				{
					"product": "volume",
					"resource": "volume_count",
					"limit": 5000,
					"unit": "count"
				}
			],
			"links": {
				"pages": {
					"last": "https://api.digitalocean.com/v2/account/resource_limits?page=2",
					"next": "https://api.digitalocean.com/v2/account/resource_limits?page=2"
				}
			},
			"meta": {
				"total": 2
			}
		}`

		fmt.Fprint(w, response)
	})

	limits, resp, err := client.Account.ResourceLimits(ctx, nil)
	if err != nil {
		t.Fatalf("Account.ResourceLimits returned error: %v", err)
	}

	expected := []ResourceLimit{
		{
			Product:  "droplet",
			Resource: "droplet_count",
			Limit:    25,
			Unit:     "count",
		},
		{
			Product:  "volume",
			Resource: "volume_count",
			Limit:    5000,
			Unit:     "count",
		},
	}
	if !reflect.DeepEqual(limits, expected) {
		t.Errorf("Account.ResourceLimits returned %+v, expected %+v", limits, expected)
	}

	expectedMeta := &Meta{Total: 2}
	if !reflect.DeepEqual(resp.Meta, expectedMeta) {
		t.Errorf("Account.ResourceLimits meta = %+v, expected %+v", resp.Meta, expectedMeta)
	}
	if resp.Links == nil || resp.Links.Pages == nil || resp.Links.Pages.Next != "https://api.digitalocean.com/v2/account/resource_limits?page=2" {
		t.Errorf("Account.ResourceLimits links = %+v, expected next page link", resp.Links)
	}
}

func TestAccountResourceLimitsWithOptions(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/account/resource_limits", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)

		expectedResources := []string{"droplet_count", "volume_count"}
		if got := r.URL.Query()["resources"]; !reflect.DeepEqual(got, expectedResources) {
			t.Errorf("query resources = %v, expected %v", got, expectedResources)
		}
		if got := r.URL.Query().Get("page"); got != "2" {
			t.Errorf("query page = %q, expected %q", got, "2")
		}
		if got := r.URL.Query().Get("per_page"); got != "50" {
			t.Errorf("query per_page = %q, expected %q", got, "50")
		}

		fmt.Fprint(w, `{"resource_limits": [{"product": "droplet", "resource": "droplet_count", "limit": 25, "unit": "count"}], "meta": {"total": 1}}`)
	})

	opt := &ResourceLimitsListOptions{
		Resources: []string{"droplet_count", "volume_count"},
		ListOptions: ListOptions{
			Page:    2,
			PerPage: 50,
		},
	}

	limits, _, err := client.Account.ResourceLimits(ctx, opt)
	if err != nil {
		t.Fatalf("Account.ResourceLimits returned error: %v", err)
	}

	expected := []ResourceLimit{
		{
			Product:  "droplet",
			Resource: "droplet_count",
			Limit:    25,
			Unit:     "count",
		},
	}
	if !reflect.DeepEqual(limits, expected) {
		t.Errorf("Account.ResourceLimits returned %+v, expected %+v", limits, expected)
	}
}

func TestResourceLimitString(t *testing.T) {
	rl := ResourceLimit{
		Product:  "droplet",
		Resource: "droplet_count",
		Limit:    25,
		Unit:     "count",
	}

	got := rl.String()
	expected := `godo.ResourceLimit{Product:"droplet", Resource:"droplet_count", Limit:25, Unit:"count"}`
	if got != expected {
		t.Errorf("\n     got %+v\nexpected %+v", got, expected)
	}
}
