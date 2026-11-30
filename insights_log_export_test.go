package godo

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

func decodeLogExportBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	return body
}

func TestInsights_LogExportDestinations(t *testing.T) {
	createdAt := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	reportAt := time.Date(2026, 11, 1, 9, 30, 0, 0, time.UTC)
	destination := &InsightsLogExportDestination{
		UUID:     "11111111-1111-1111-1111-111111111111",
		Name:     "Grafana Cloud",
		Endpoint: "https://otlp.example.com/otlp",
		Headers: []InsightsLogExportDestinationHeader{
			{Name: "X-Scope-OrgID", Value: "tenant-1"},
			{Name: "Authorization", Secret: true, SecretConfigured: true},
		},
		Enabled: true,
		Status: &InsightsLogExportDestinationStatus{
			DeliveryStatus: InsightsLogExportDeliveryStatusError,
			Regions: []InsightsLogExportRegionStatus{{
				Region:         "nyc3",
				DeliveryStatus: InsightsLogExportDeliveryStatusError,
				Error: &InsightsLogExportDeliveryError{
					Code:       InsightsLogExportErrorCodeAuthenticationFailed,
					HTTPStatus: 401,
					Message:    "authentication failed",
				},
				LastReportAt: &reportAt,
			}},
		},
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	}

	t.Run("get omits secret values and reports secret_configured", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/destinations/11111111-1111-1111-1111-111111111111", func(w http.ResponseWriter, r *http.Request) {
			testMethod(t, r, http.MethodGet)
			fmt.Fprint(w, `{"destination":{
				"uuid":"11111111-1111-1111-1111-111111111111","name":"Grafana Cloud",
				"endpoint":"https://otlp.example.com/otlp","enabled":true,
				"headers":[
					{"name":"X-Scope-OrgID","value":"tenant-1","secret":false,"secret_configured":false},
					{"name":"Authorization","secret":true,"secret_configured":true}
				],
				"status":{"delivery_status":"DELIVERY_STATUS_ERROR","regions":[{
					"region":"nyc3","delivery_status":"DELIVERY_STATUS_ERROR",
					"error":{"code":"ERROR_CODE_AUTHENTICATION_FAILED","http_status":401,"message":"authentication failed"},
					"last_report_at":"2026-11-01T09:30:00Z"}]},
				"created_at":"2026-11-01T09:00:00Z","updated_at":"2026-11-01T09:00:00Z"}}`)
		})
		got, _, err := client.Insights.GetLogExportDestination(ctx, destination.UUID)
		if err != nil {
			t.Fatalf("GetLogExportDestination: %v", err)
		}
		if !reflect.DeepEqual(got, destination) {
			t.Errorf("got %+v, want %+v", got, destination)
		}
		plain, secret := got.Headers[0], got.Headers[1]
		if plain.Secret || plain.Value != "tenant-1" {
			t.Errorf("non-secret header = %+v, want plaintext value", plain)
		}
		if !secret.Secret || !secret.SecretConfigured || secret.Value != "" {
			t.Errorf("secret header = %+v, want no value and secret_configured", secret)
		}
	})

	t.Run("list encodes nested pagination and filters", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/destinations", func(w http.ResponseWriter, r *http.Request) {
			testMethod(t, r, http.MethodGet)
			q := r.URL.Query()
			want := map[string]string{
				"pagination.page":           "2",
				"pagination.per_page":       "25",
				"pagination.sort":           InsightsLogExportDestinationSortName,
				"pagination.sort_direction": "desc",
				"name":                      "graf",
				"enabled":                   "false",
			}
			for k, v := range want {
				if q.Get(k) != v {
					t.Errorf("query %s = %q, want %q (raw %s)", k, q.Get(k), v, r.URL.RawQuery)
				}
			}
			fmt.Fprintf(w, `{"destinations":[%s],"pagination":{"page":2,"pages":3,"per_page":25,"total":60}}`, mustJSON(destination))
		})
		got, resp, err := client.Insights.ListLogExportDestinations(ctx, &InsightsLogExportDestinationListOptions{
			Page:          2,
			PerPage:       25,
			Sort:          InsightsLogExportDestinationSortName,
			SortDirection: InsightsLogExportSortDescending,
			Name:          "graf",
			Enabled:       Bool(false),
		})
		if err != nil {
			t.Fatalf("ListLogExportDestinations: %v", err)
		}
		want := &InsightsLogExportDestinationList{
			Destinations: []InsightsLogExportDestination{*destination},
			Pagination:   &InsightsLogExportPagination{Page: 2, Pages: 3, PerPage: 25, Total: 60},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
		if resp.Meta == nil || resp.Meta.Total != 60 || resp.Meta.Page != 2 || resp.Meta.Pages != 3 {
			t.Errorf("Meta = %+v, want Total=60 Page=2 Pages=3", resp.Meta)
		}
	})

	t.Run("list without options sends no query and omits unset enabled", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/destinations", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.RawQuery != "" {
				t.Errorf("query = %q, want empty", r.URL.RawQuery)
			}
			fmt.Fprint(w, `{"pagination":{"page":1,"pages":0,"per_page":20,"total":0}}`)
		})
		got, _, err := client.Insights.ListLogExportDestinations(ctx, &InsightsLogExportDestinationListOptions{})
		if err != nil {
			t.Fatalf("ListLogExportDestinations: %v", err)
		}
		if len(got.Destinations) != 0 || got.Pagination == nil || got.Pagination.Total != 0 {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("create sends secret headers and returns redacted destination", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/destinations", func(w http.ResponseWriter, r *http.Request) {
			testMethod(t, r, http.MethodPost)
			body := decodeLogExportBody(t, r)
			want := map[string]any{
				"name":     "Grafana Cloud",
				"endpoint": "https://otlp.example.com/otlp",
				"enabled":  false,
				"headers": []any{
					map[string]any{"name": "X-Scope-OrgID", "value": "tenant-1"},
					map[string]any{"name": "Authorization", "value": "Bearer s3cret", "secret": true},
				},
			}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %v, want %v", body, want)
			}
			fmt.Fprintf(w, `{"destination":%s}`, mustJSON(destination))
		})
		got, _, err := client.Insights.CreateLogExportDestination(ctx, &InsightsLogExportDestinationCreateRequest{
			Name:     "Grafana Cloud",
			Endpoint: "https://otlp.example.com/otlp",
			Headers: []InsightsLogExportHeader{
				{Name: "X-Scope-OrgID", Value: "tenant-1"},
				{Name: "Authorization", Value: "Bearer s3cret", Secret: true},
			},
			Enabled: Bool(false),
		})
		if err != nil {
			t.Fatalf("CreateLogExportDestination: %v", err)
		}
		if !reflect.DeepEqual(got, destination) {
			t.Errorf("got %+v, want %+v", got, destination)
		}
	})

	t.Run("update keeps stored secret with empty value and omits unset fields", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/destinations/11111111-1111-1111-1111-111111111111", func(w http.ResponseWriter, r *http.Request) {
			testMethod(t, r, http.MethodPut)
			body := decodeLogExportBody(t, r)
			want := map[string]any{
				"enabled": true,
				"headers": []any{
					// Echoed from a read: secret_configured is sent and ignored by the server.
					map[string]any{"name": "Authorization", "secret": true, "secret_configured": true},
				},
			}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %v, want %v", body, want)
			}
			fmt.Fprintf(w, `{"destination":%s}`, mustJSON(destination))
		})
		_, _, err := client.Insights.UpdateLogExportDestination(ctx, destination.UUID, &InsightsLogExportDestinationUpdateRequest{
			Enabled: Bool(true),
			Headers: []InsightsLogExportHeader{{Name: "Authorization", Secret: true, SecretConfigured: true}},
		})
		if err != nil {
			t.Fatalf("UpdateLogExportDestination: %v", err)
		}
	})

	t.Run("update encodes enabled false and empty non-nil headers", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/destinations/11111111-1111-1111-1111-111111111111", func(w http.ResponseWriter, r *http.Request) {
			body := decodeLogExportBody(t, r)
			want := map[string]any{
				"enabled": false,
				"headers": []any{},
			}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %#v, want %#v", body, want)
			}
			fmt.Fprintf(w, `{"destination":%s}`, mustJSON(destination))
		})
		if _, _, err := client.Insights.UpdateLogExportDestination(ctx, destination.UUID, &InsightsLogExportDestinationUpdateRequest{
			Enabled: Bool(false),
			Headers: []InsightsLogExportHeader{},
		}); err != nil {
			t.Fatalf("UpdateLogExportDestination: %v", err)
		}
	})

	t.Run("update demotes a secret by sending secret false with a value", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/destinations/11111111-1111-1111-1111-111111111111", func(w http.ResponseWriter, r *http.Request) {
			body := decodeLogExportBody(t, r)
			want := map[string]any{
				"headers": []any{
					map[string]any{"name": "Authorization", "value": "Bearer plaintext"},
				},
			}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %#v, want %#v", body, want)
			}
			fmt.Fprintf(w, `{"destination":%s}`, mustJSON(destination))
		})
		if _, _, err := client.Insights.UpdateLogExportDestination(ctx, destination.UUID, &InsightsLogExportDestinationUpdateRequest{
			Headers: []InsightsLogExportHeader{{Name: "Authorization", Value: "Bearer plaintext"}},
		}); err != nil {
			t.Fatalf("UpdateLogExportDestination: %v", err)
		}
	})

	t.Run("WritableHeaders round-trips a get into a keep-secrets update", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/destinations/11111111-1111-1111-1111-111111111111", func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet:
				fmt.Fprint(w, `{"destination":{
					"uuid":"11111111-1111-1111-1111-111111111111","name":"Grafana Cloud",
					"endpoint":"https://otlp.example.com/otlp","enabled":true,
					"headers":[
						{"name":"X-Scope-OrgID","value":"tenant-1"},
						{"name":"Authorization","secret":true,"secret_configured":true}
					],
					"created_at":"2026-11-01T09:00:00Z","updated_at":"2026-11-01T09:00:00Z"}}`)
			case http.MethodPut:
				body := decodeLogExportBody(t, r)
				want := map[string]any{
					"headers": []any{
						map[string]any{"name": "X-Scope-OrgID", "value": "tenant-1"},
						map[string]any{"name": "Authorization", "secret": true},
					},
				}
				if !reflect.DeepEqual(body, want) {
					t.Errorf("body = %#v, want %#v", body, want)
				}
				fmt.Fprintf(w, `{"destination":%s}`, mustJSON(destination))
			default:
				t.Errorf("unexpected method %s", r.Method)
			}
		})
		got, _, err := client.Insights.GetLogExportDestination(ctx, destination.UUID)
		if err != nil {
			t.Fatalf("GetLogExportDestination: %v", err)
		}
		if _, _, err := client.Insights.UpdateLogExportDestination(ctx, got.UUID, &InsightsLogExportDestinationUpdateRequest{
			Headers: got.WritableHeaders(),
		}); err != nil {
			t.Fatalf("UpdateLogExportDestination: %v", err)
		}
	})

	t.Run("update always encodes headers so a nil list is an explicit clear", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/destinations/11111111-1111-1111-1111-111111111111", func(w http.ResponseWriter, r *http.Request) {
			body := decodeLogExportBody(t, r)
			headers, ok := body["headers"]
			if !ok || headers != nil {
				t.Errorf("headers = %#v (present=%v), want explicit null", headers, ok)
			}
			if body["name"] != "renamed" {
				t.Errorf("name = %v", body["name"])
			}
			fmt.Fprintf(w, `{"destination":%s}`, mustJSON(destination))
		})
		name := "renamed"
		if _, _, err := client.Insights.UpdateLogExportDestination(ctx, destination.UUID, &InsightsLogExportDestinationUpdateRequest{Name: &name}); err != nil {
			t.Fatalf("UpdateLogExportDestination: %v", err)
		}
	})

	t.Run("delete", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/destinations/11111111-1111-1111-1111-111111111111", func(w http.ResponseWriter, r *http.Request) {
			testMethod(t, r, http.MethodDelete)
			fmt.Fprint(w, `{}`)
		})
		if _, err := client.Insights.DeleteLogExportDestination(ctx, destination.UUID); err != nil {
			t.Fatalf("DeleteLogExportDestination: %v", err)
		}
	})

	t.Run("paths escape the uuid", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/destinations/not%2Fa%20uuid", func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `{"destination":%s}`, mustJSON(destination))
		})
		if _, _, err := client.Insights.GetLogExportDestination(ctx, "not/a uuid"); err != nil {
			t.Fatalf("GetLogExportDestination: %v", err)
		}
	})
}

func TestInsights_LogExportTestDestination(t *testing.T) {
	t.Run("saved destination by uuid", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/destinations/11111111-1111-1111-1111-111111111111/test", func(w http.ResponseWriter, r *http.Request) {
			testMethod(t, r, http.MethodPost)
			// Gateway EmitDefaults-off: success:false is omitted.
			fmt.Fprint(w, `{"error":{"code":"ERROR_CODE_TIMEOUT","http_status":504,"message":"timed out"}}`)
		})
		got, _, err := client.Insights.TestLogExportDestination(ctx, "11111111-1111-1111-1111-111111111111")
		if err != nil {
			t.Fatalf("TestLogExportDestination: %v", err)
		}
		want := &InsightsLogExportTestResult{
			Success: false,
			Error: &InsightsLogExportDeliveryError{
				Code:       InsightsLogExportErrorCodeTimeout,
				HTTPStatus: 504,
				Message:    "timed out",
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("unsaved config", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/destinations/test", func(w http.ResponseWriter, r *http.Request) {
			testMethod(t, r, http.MethodPost)
			body := decodeLogExportBody(t, r)
			want := map[string]any{
				"destination_config": map[string]any{
					"endpoint": "https://otlp.example.com/otlp",
					"headers": []any{
						map[string]any{"name": "Authorization", "value": "Bearer s3cret", "secret": true},
					},
				},
			}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %v, want %v", body, want)
			}
			fmt.Fprint(w, `{"success":true}`)
		})
		got, _, err := client.Insights.TestLogExportDestinationConfig(ctx, &InsightsLogExportDestinationConfig{
			Endpoint: "https://otlp.example.com/otlp",
			Headers:  []InsightsLogExportHeader{{Name: "Authorization", Value: "Bearer s3cret", Secret: true}},
		})
		if err != nil {
			t.Fatalf("TestLogExportDestinationConfig: %v", err)
		}
		if !got.Success || got.Error != nil {
			t.Errorf("got %+v, want success", got)
		}
	})

	t.Run("unsaved config omits nil enabled and includes name", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/destinations/test", func(w http.ResponseWriter, r *http.Request) {
			body := decodeLogExportBody(t, r)
			cfg, _ := body["destination_config"].(map[string]any)
			if cfg["name"] != "probe" {
				t.Errorf("name = %v", cfg["name"])
			}
			if _, ok := cfg["enabled"]; ok {
				t.Errorf("enabled present in %v, want omitted", cfg)
			}
			fmt.Fprint(w, `{"success":true}`)
		})
		got, _, err := client.Insights.TestLogExportDestinationConfig(ctx, &InsightsLogExportDestinationConfig{
			Name:     "probe",
			Endpoint: "https://otlp.example.com/otlp",
		})
		if err != nil {
			t.Fatalf("TestLogExportDestinationConfig: %v", err)
		}
		if !got.Success {
			t.Errorf("got %+v, want success", got)
		}
	})
}

func TestInsights_LogExportPolicies(t *testing.T) {
	createdAt := time.Date(2026, 11, 2, 8, 0, 0, 0, time.UTC)
	policy := &InsightsLogExportPolicy{
		UUID:            "22222222-2222-2222-2222-222222222222",
		Name:            "nyc3 droplets",
		DestinationUUID: "11111111-1111-1111-1111-111111111111",
		ResourceURNs:    []string{"do:droplet:12345"},
		Region:          "nyc3",
		Enabled:         false,
		CreatedAt:       createdAt,
		UpdatedAt:       createdAt,
	}

	t.Run("get decodes a disabled policy", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/policies/22222222-2222-2222-2222-222222222222", func(w http.ResponseWriter, r *http.Request) {
			testMethod(t, r, http.MethodGet)
			fmt.Fprintf(w, `{"policy":%s}`, mustJSON(policy))
		})
		got, _, err := client.Insights.GetLogExportPolicy(ctx, policy.UUID)
		if err != nil {
			t.Fatalf("GetLogExportPolicy: %v", err)
		}
		if got.Enabled {
			t.Errorf("Enabled = true, want false")
		}
		if !reflect.DeepEqual(got, policy) {
			t.Errorf("got %+v, want %+v", got, policy)
		}
	})

	t.Run("list encodes nested pagination and filters", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/policies", func(w http.ResponseWriter, r *http.Request) {
			testMethod(t, r, http.MethodGet)
			q := r.URL.Query()
			want := map[string]string{
				"pagination.page":           "1",
				"pagination.per_page":       "10",
				"pagination.sort":           InsightsLogExportPolicySortRegion,
				"pagination.sort_direction": "asc",
				"name":                      "droplets",
				"destination_uuid":          "11111111-1111-1111-1111-111111111111",
				"region":                    "nyc3",
				"enabled":                   "false",
			}
			for k, v := range want {
				if q.Get(k) != v {
					t.Errorf("query %s = %q, want %q (raw %s)", k, q.Get(k), v, r.URL.RawQuery)
				}
			}
			fmt.Fprintf(w, `{"policies":[%s],"pagination":{"page":1,"pages":1,"per_page":10,"total":1}}`, mustJSON(policy))
		})
		got, resp, err := client.Insights.ListLogExportPolicies(ctx, &InsightsLogExportPolicyListOptions{
			Page:            1,
			PerPage:         10,
			Sort:            InsightsLogExportPolicySortRegion,
			SortDirection:   InsightsLogExportSortAscending,
			Name:            "droplets",
			DestinationUUID: "11111111-1111-1111-1111-111111111111",
			Region:          "nyc3",
			Enabled:         Bool(false),
		})
		if err != nil {
			t.Fatalf("ListLogExportPolicies: %v", err)
		}
		want := &InsightsLogExportPolicyList{
			Policies:   []InsightsLogExportPolicy{*policy},
			Pagination: &InsightsLogExportPagination{Page: 1, Pages: 1, PerPage: 10, Total: 1},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
		if resp.Meta == nil || resp.Meta.Total != 1 || resp.Meta.Page != 1 || resp.Meta.Pages != 1 {
			t.Errorf("Meta = %+v, want Total=1 Page=1 Pages=1", resp.Meta)
		}
	})

	t.Run("create with enabled false", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/policies", func(w http.ResponseWriter, r *http.Request) {
			testMethod(t, r, http.MethodPost)
			body := decodeLogExportBody(t, r)
			want := map[string]any{
				"name":             "nyc3 droplets",
				"destination_uuid": "11111111-1111-1111-1111-111111111111",
				"resource_urns":    []any{"do:droplet:12345"},
				"region":           "nyc3",
				"enabled":          false,
			}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %v, want %v", body, want)
			}
			fmt.Fprintf(w, `{"policy":%s}`, mustJSON(policy))
		})
		got, _, err := client.Insights.CreateLogExportPolicy(ctx, &InsightsLogExportPolicyCreateRequest{
			Name:            "nyc3 droplets",
			DestinationUUID: "11111111-1111-1111-1111-111111111111",
			ResourceURNs:    []string{"do:droplet:12345"},
			Region:          "nyc3",
			Enabled:         Bool(false),
		})
		if err != nil {
			t.Fatalf("CreateLogExportPolicy: %v", err)
		}
		if got.Enabled || !reflect.DeepEqual(got, policy) {
			t.Errorf("got %+v, want %+v", got, policy)
		}
	})

	t.Run("create omits enabled so the server default applies", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/policies", func(w http.ResponseWriter, r *http.Request) {
			body := decodeLogExportBody(t, r)
			if _, ok := body["enabled"]; ok {
				t.Errorf("enabled present in %v, want omitted", body)
			}
			fmt.Fprintf(w, `{"policy":%s}`, mustJSON(policy))
		})
		_, _, err := client.Insights.CreateLogExportPolicy(ctx, &InsightsLogExportPolicyCreateRequest{
			Name: "p", DestinationUUID: "d", Region: "nyc3",
		})
		if err != nil {
			t.Fatalf("CreateLogExportPolicy: %v", err)
		}
	})

	t.Run("update toggles enabled and always encodes resource_urns", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/policies/22222222-2222-2222-2222-222222222222", func(w http.ResponseWriter, r *http.Request) {
			testMethod(t, r, http.MethodPut)
			body := decodeLogExportBody(t, r)
			want := map[string]any{
				"enabled":       false,
				"resource_urns": nil,
			}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %#v, want %#v", body, want)
			}
			fmt.Fprintf(w, `{"policy":%s}`, mustJSON(policy))
		})
		got, _, err := client.Insights.UpdateLogExportPolicy(ctx, policy.UUID, &InsightsLogExportPolicyUpdateRequest{Enabled: Bool(false)})
		if err != nil {
			t.Fatalf("UpdateLogExportPolicy: %v", err)
		}
		if got.Enabled {
			t.Errorf("Enabled = true, want false")
		}
	})

	t.Run("delete", func(t *testing.T) {
		setup()
		defer teardown()
		mux.HandleFunc("/v2/insights/log-export/policies/22222222-2222-2222-2222-222222222222", func(w http.ResponseWriter, r *http.Request) {
			testMethod(t, r, http.MethodDelete)
			fmt.Fprint(w, `{}`)
		})
		if _, err := client.Insights.DeleteLogExportPolicy(ctx, policy.UUID); err != nil {
			t.Fatalf("DeleteLogExportPolicy: %v", err)
		}
	})
}

func TestInsights_LogExportForbidden(t *testing.T) {
	setup()
	defer teardown()

	const destUUID = "11111111-1111-1111-1111-111111111111"
	const policyUUID = "22222222-2222-2222-2222-222222222222"

	mux.HandleFunc("/v2/insights/log-export/destinations", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		switch r.Method {
		case http.MethodGet:
			fmt.Fprint(w, `{"id":"forbidden","message":"missing insights:read"}`)
		case http.MethodPost:
			fmt.Fprint(w, `{"id":"forbidden","message":"missing insights:create"}`)
		}
	})
	mux.HandleFunc("/v2/insights/log-export/destinations/"+destUUID, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		switch r.Method {
		case http.MethodGet:
			fmt.Fprint(w, `{"id":"forbidden","message":"missing insights:read"}`)
		case http.MethodPut:
			fmt.Fprint(w, `{"id":"forbidden","message":"missing insights:update"}`)
		case http.MethodDelete:
			fmt.Fprint(w, `{"id":"forbidden","message":"missing insights:delete"}`)
		}
	})
	mux.HandleFunc("/v2/insights/log-export/destinations/"+destUUID+"/test", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"id":"forbidden","message":"missing insights:update"}`)
	})
	mux.HandleFunc("/v2/insights/log-export/destinations/test", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"id":"forbidden","message":"missing insights:update"}`)
	})
	mux.HandleFunc("/v2/insights/log-export/policies", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"id":"forbidden","message":"missing insights:read"}`)
	})
	mux.HandleFunc("/v2/insights/log-export/policies/"+policyUUID, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"id":"forbidden","message":"missing insights:delete"}`)
	})

	check := func(name, wantPerm string, resp *Response, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: expected an error", name)
		}
		var errResp *ErrorResponse
		if !errors.As(err, &errResp) {
			t.Fatalf("%s: error = %T %v, want *ErrorResponse", name, err, err)
		}
		if errResp.Response.StatusCode != http.StatusForbidden || !strings.Contains(errResp.Message, wantPerm) {
			t.Errorf("%s: error = %+v, want 403 naming %s", name, errResp, wantPerm)
		}
		if resp == nil || resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s: resp = %+v, want status 403", name, resp)
		}
	}

	dests, resp, err := client.Insights.ListLogExportDestinations(ctx, nil)
	if dests != nil {
		t.Errorf("destinations = %+v, want nil", dests)
	}
	check("ListLogExportDestinations", "insights:read", resp, err)

	_, resp, err = client.Insights.CreateLogExportDestination(ctx, &InsightsLogExportDestinationCreateRequest{Name: "n", Endpoint: "https://otlp.example.com"})
	check("CreateLogExportDestination", "insights:create", resp, err)

	_, resp, err = client.Insights.GetLogExportDestination(ctx, destUUID)
	check("GetLogExportDestination", "insights:read", resp, err)

	_, resp, err = client.Insights.UpdateLogExportDestination(ctx, destUUID, &InsightsLogExportDestinationUpdateRequest{})
	check("UpdateLogExportDestination", "insights:update", resp, err)

	resp, err = client.Insights.DeleteLogExportDestination(ctx, destUUID)
	check("DeleteLogExportDestination", "insights:delete", resp, err)

	_, resp, err = client.Insights.TestLogExportDestination(ctx, destUUID)
	check("TestLogExportDestination", "insights:update", resp, err)

	_, resp, err = client.Insights.TestLogExportDestinationConfig(ctx, &InsightsLogExportDestinationConfig{Endpoint: "https://otlp.example.com"})
	check("TestLogExportDestinationConfig", "insights:update", resp, err)

	policies, resp, err := client.Insights.ListLogExportPolicies(ctx, nil)
	if policies != nil {
		t.Errorf("policies = %+v, want nil", policies)
	}
	check("ListLogExportPolicies", "insights:read", resp, err)

	resp, err = client.Insights.DeleteLogExportPolicy(ctx, policyUUID)
	check("DeleteLogExportPolicy", "insights:delete", resp, err)
}
