package godo

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestActionGatewayPublicOperations(t *testing.T) {
	type operation struct {
		resource, name, method, path, query, body string
		args                                      []interface{}
	}
	ctx := context.Background()
	operations := []operation{
		{"Tools", "List", "GET", "/tools", "page=2&per_page=7&toolkit_id=exa", "", []interface{}{&ActionGatewayToolListOptions{ToolkitID: "exa", Page: 2, PerPage: 7}}},
		{"Tools", "ListVersions", "GET", "/tools/exa/versions", "page_size=5&page_token=next", "", []interface{}{"exa", &ActionGatewayCursorOptions{PageSize: 5, PageToken: "next"}}},
		{"Tools", "ListToolkits", "GET", "/tools/toolkits", "", "", nil},
		{"Tools", "ListProviders", "GET", "/tools/providers", "", "", nil},
		{"Tools", "Search", "GET", "/tools/search", "provider=a&provider=b&query=foo+bar", "", []interface{}{&ActionGatewayToolSearchOptions{Providers: []string{"a", "b"}, Query: "foo bar"}}},
		{"Tools", "SearchProviders", "GET", "/tools/providers/search", "page_token=next", "", []interface{}{&ActionGatewayProviderSearchOptions{PageToken: "next"}}},
		{"Tools", "ListHealth", "GET", "/tools/health", "provider=exa&window=HEALTH_WINDOW_ONE_HOUR", "", []interface{}{&ActionGatewayHealthOptions{Provider: "exa", Window: "HEALTH_WINDOW_ONE_HOUR"}}},
		{"Tools", "ListProviderHealth", "GET", "/tools/health/providers", "", "", []interface{}{(*ActionGatewayHealthOptions)(nil)}},
		{"Tools", "GetHealth", "GET", "/tools/health/tools/exa", "include_history=true", "", []interface{}{"exa", &ActionGatewayToolHealthOptions{IncludeHistory: true}}},
		{"Toolbelts", "Create", "POST", "/toolbelts", "", `{"name":"belt","tools":["exa"]}`, []interface{}{&ActionGatewayToolbeltCreateRequest{Name: "belt", Tools: []string{"exa"}}}},
		{"Toolbelts", "List", "GET", "/toolbelts", "status=active", "", []interface{}{&ActionGatewayToolbeltsListOptions{Status: "active"}}},
		{"Toolbelts", "Search", "GET", "/toolbelts/search", "query=find", "", []interface{}{&ActionGatewayToolbeltsSearchOptions{Query: "find"}}},
		{"Toolbelts", "Get", "GET", "/toolbelts/belt", "version=2", "", []interface{}{"belt", &ActionGatewayGetToolbeltOptions{Version: "2"}}},
		{"Toolbelts", "Delete", "DELETE", "/toolbelts/belt", "", "", []interface{}{"belt"}},
		{"Toolbelts", "AddTools", "POST", "/toolbelts/belt/tools/add", "", `{"tools":["exa"]}`, []interface{}{"belt", &ActionGatewayToolbeltToolsRequest{Tools: []string{"exa"}}}},
		{"Toolbelts", "RemoveTools", "POST", "/toolbelts/belt/tools/remove", "", `{"tools":["exa"]}`, []interface{}{"belt", &ActionGatewayToolbeltToolsRequest{Tools: []string{"exa"}}}},
		{"Toolbelts", "ListProviders", "GET", "/toolbelts/belt/providers", "page=2", "", []interface{}{"belt", &ActionGatewayToolbeltProviderOptions{Page: 2}}},
		{"Toolbelts", "ListProviderTools", "GET", "/toolbelts/belt/providers/exa/tools", "search=web", "", []interface{}{"belt", "exa", &ActionGatewayToolbeltProviderOptions{Search: "web"}}},
		{"OutputViews", "Create", "POST", "/output-views", "", `{"tool":"exa","name":"titles","fields":["title"]}`, []interface{}{&ActionGatewayOutputViewCreateRequest{Tool: "exa", Name: "titles", Fields: []string{"title"}}}},
		{"OutputViews", "Preview", "POST", "/output-views/preview", "", `{"tool":"exa","fields":["title"]}`, []interface{}{&ActionGatewayOutputViewPreviewRequest{Tool: "exa", Fields: []string{"title"}}}},
		{"OutputViews", "List", "GET", "/output-views", "page_token=cursor&tool=exa", "", []interface{}{&ActionGatewayOutputViewListOptions{Tool: "exa", PageToken: "cursor"}}},
		{"OutputViews", "Get", "GET", "/output-views/one", "", "", []interface{}{"one"}},
		{"OutputViews", "Delete", "DELETE", "/output-views/one", "", "", []interface{}{"one"}},
		{"MCPServers", "Create", "POST", "/mcp-servers", "", `{"serverRef":"docs","endpoint":"https://example.com/mcp"}`, []interface{}{&ActionGatewayMCPServerCreateRequest{ServerRef: "docs", Endpoint: "https://example.com/mcp"}}},
		{"MCPServers", "List", "GET", "/mcp-servers", "", "", nil},
		{"MCPServers", "Get", "GET", "/mcp-servers/docs", "", "", []interface{}{"docs"}},
		{"MCPServers", "Update", "PATCH", "/mcp-servers/docs", "", `{"description":"new"}`, []interface{}{"docs", &ActionGatewayMCPServerUpdateRequest{Description: "new"}}},
		{"MCPServers", "Delete", "DELETE", "/mcp-servers/docs", "", "", []interface{}{"docs"}},
		{"MCPServers", "Resync", "POST", "/mcp-servers/docs/resync", "", `{"user_id":"alice"}`, []interface{}{"docs", &ActionGatewayMCPServerResyncRequest{UserID: "alice"}}},
		{"MCPServers", "ListTools", "GET", "/mcp-servers/docs/tools", "", "", []interface{}{"docs"}},
		{"MCPServers", "UpdateTools", "PUT", "/mcp-servers/docs/tools", "", `{"enabledToolSlugs":["one"]}`, []interface{}{"docs", &ActionGatewayMCPServerToolsUpdateRequest{EnabledToolSlugs: []string{"one"}}}},
		{"Connections", "Create", "POST", "/connections", "", `{"provider":"jira","user_id":"alice","credential":{"team_credential":{"credential_id":"cred"}},"network":{"vpc":{"vpc_uuid":"vpc","destinations":[{"host":"internal","port":443,"allowed_ip_cidrs":["10.0.0.0/8"]}]}}}`, []interface{}{&ActionGatewayConnectionCreateRequest{Provider: "jira", UserID: "alice", Credential: &ActionGatewayConnectionCredential{TeamCredential: &ActionGatewayTeamCredential{CredentialID: "cred"}}, Network: &ActionGatewayConnectionCreateNetwork{VPC: &ActionGatewayConnectionCreateVPC{VPCUUID: "vpc", Destinations: []ActionGatewayConnectionDestination{{Host: "internal", Port: 443, AllowedIPCIDRs: []string{"10.0.0.0/8"}}}}}}}},
		{"Connections", "List", "GET", "/connections", "provider=jira&sort_direction=desc", "", []interface{}{&ActionGatewayConnectionListOptions{Provider: "jira", SortDirection: "desc"}}},
		{"Connections", "Get", "GET", "/connections/id", "", "", []interface{}{"id"}},
		{"Connections", "Delete", "DELETE", "/connections/id", "", "", []interface{}{"id"}},
		{"ProviderCredentials", "Create", "POST", "/provider-credentials", "", `{"provider":"github","kind":"PROVIDER_CREDENTIAL_KIND_OAUTH_CLIENT","display_name":"Production","client_id":"client","client_secret":"secret","reusable_by_team":true}`, []interface{}{&ActionGatewayProviderCredentialCreateRequest{Provider: "github", Kind: ActionGatewayProviderCredentialKindOAuthClient, DisplayName: "Production", ClientID: "client", ClientSecret: "secret", ReusableByTeam: true}}},
		{"ProviderCredentials", "List", "GET", "/provider-credentials", "provider=github", "", []interface{}{&ActionGatewayProviderCredentialListOptions{Provider: "github"}}},
		{"ProviderCredentials", "Get", "GET", "/provider-credentials/cred%2F1", "", "", []interface{}{"cred/1"}},
		{"ProviderCredentials", "Update", "PATCH", "/provider-credentials/cred", "", `{"client_id":"client","client_secret":"rotated"}`, []interface{}{"cred", &ActionGatewayProviderCredentialUpdateRequest{ClientID: "client", ClientSecret: "rotated"}}},
		{"ProviderCredentials", "Delete", "DELETE", "/provider-credentials/cred", "", "", []interface{}{"cred"}},
		{"Sessions", "Create", "POST", "/sessions", "", `{"name":"test","tools":[]}`, []interface{}{&ActionGatewaySessionCreateRequest{Name: "test", Tools: []string{}}}},
		{"Sessions", "List", "GET", "/sessions", "end_user_id=alice&page=2", "", []interface{}{&ActionGatewaySessionListOptions{EndUserID: "alice", Page: 2}}},
		{"Sessions", "Search", "GET", "/sessions/search", "page_token=cursor&query=alice", "", []interface{}{&ActionGatewaySessionSearchOptions{Query: "alice", PageToken: "cursor"}}},
		{"Sessions", "Delete", "DELETE", "/sessions/do:managed_agent_session:abc", "", "", []interface{}{"do:managed_agent_session:abc"}},
		{"Endpoints", "Create", "POST", "/endpoints", "", `{"name":"support-agent","version":{"actor_id":"alice","policy":{"defaultAction":"ask"}},"owning_user_id":"owner-uuid","is_default":true}`, []interface{}{&ActionGatewayEndpointCreateRequest{Name: "support-agent", Version: &ActionGatewayEndpointVersionSpec{ActorID: "alice", Policy: &ActionGatewaySessionPolicy{DefaultAction: "ask"}}, OwningUserID: "owner-uuid", IsDefault: true}}},
		{"Endpoints", "List", "GET", "/endpoints", "actor_id=alice&name=support-agent&owning_user_id=owner-uuid&page_size=20", "", []interface{}{&ActionGatewayEndpointListOptions{Name: "support-agent", ActorID: "alice", OwningUserID: "owner-uuid", PageSize: 20}}},
		{"Endpoints", "Search", "GET", "/endpoints/search", "owning_user_id=owner-uuid&page_token=cursor&query=support", "", []interface{}{&ActionGatewayEndpointSearchOptions{Query: "support", OwningUserID: "owner-uuid", PageToken: "cursor"}}},
		{"Endpoints", "Get", "GET", "/endpoints/1b4d4e0f-9a7c-4d5b-8f3c-2a6e6e8f0a13", "", "", []interface{}{"1b4d4e0f-9a7c-4d5b-8f3c-2a6e6e8f0a13"}},
		{"Endpoints", "Update", "PATCH", "/endpoints/endpoint-id", "", `{"name":"renamed"}`, []interface{}{"endpoint-id", &ActionGatewayEndpointUpdateRequest{Name: "renamed"}}},
		{"Endpoints", "Delete", "DELETE", "/endpoints/endpoint-id", "", "", []interface{}{"endpoint-id"}},
		{"Endpoints", "ListVersions", "GET", "/endpoints/endpoint-id/versions", "page_size=10", "", []interface{}{"endpoint-id", &ActionGatewayCursorOptions{PageSize: 10}}},
		{"Endpoints", "CreateVersion", "POST", "/endpoints/endpoint-id/versions", "", `{"tools":["exa_web_search@1"]}`, []interface{}{"endpoint-id", &ActionGatewayEndpointVersionSpec{Tools: []string{"exa_web_search@1"}}}},
		{"Endpoints", "PromoteVersion", "POST", "/endpoints/endpoint-id/versions:promote", "", `{"version_id":"1b4d4e0f-9a7c-4d5b-8f3c-2a6e6e8f0a13.v1"}`, []interface{}{"endpoint-id", &ActionGatewayEndpointPromotionRequest{VersionID: "1b4d4e0f-9a7c-4d5b-8f3c-2a6e6e8f0a13.v1"}}},
		{"Endpoints", "GetVersion", "GET", "/endpoint-versions/1b4d4e0f-9a7c-4d5b-8f3c-2a6e6e8f0a13.v1", "", "", []interface{}{"1b4d4e0f-9a7c-4d5b-8f3c-2a6e6e8f0a13.v1"}},
		{"Endpoints", "DeleteVersion", "DELETE", "/endpoint-versions/1b4d4e0f-9a7c-4d5b-8f3c-2a6e6e8f0a13.v1", "", "", []interface{}{"1b4d4e0f-9a7c-4d5b-8f3c-2a6e6e8f0a13.v1"}},
		{"Users", "List", "GET", "/users", "sort=created_at", "", []interface{}{&ActionGatewayUsersListOptions{Sort: "created_at"}}},
		{"Users", "Get", "GET", "/users/alice%2Fbob", "", "", []interface{}{"alice/bob"}},
		{"ActorLimits", "Get", "GET", "/actors/alice/limits", "", "", []interface{}{"alice"}},
		{"ActorLimits", "Set", "POST", "/actors/alice/limits:set", "", `{"overrides":[{"category":"LIMIT_CATEGORY_WEB_SEARCH_REQUESTS_PER_MINUTE","requests_per_minute":"10"}]}`, []interface{}{"alice", &ActionGatewaySetLimitsRequest{Overrides: []ActionGatewayLimitOverride{{Category: "LIMIT_CATEGORY_WEB_SEARCH_REQUESTS_PER_MINUTE", RequestsPerMinute: "10"}}}}},
		{"ActorLimits", "Clear", "POST", "/actors/alice/limits:clear", "", `{"categories":["LIMIT_CATEGORY_WEB_SEARCH_REQUESTS_PER_MINUTE"]}`, []interface{}{"alice", &ActionGatewayClearLimitsRequest{Categories: []string{"LIMIT_CATEGORY_WEB_SEARCH_REQUESTS_PER_MINUTE"}}}},
	}
	if len(operations) != 60 {
		t.Fatalf("expected all 60 public operations, got %d", len(operations))
	}
	for _, operation := range operations {
		t.Run(operation.resource+"/"+operation.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.Method != operation.method || request.URL.EscapedPath() != actionGatewayPath+operation.path || request.URL.RawQuery != operation.query {
					t.Errorf("request = %s %s?%s, want %s %s?%s", request.Method, request.URL.EscapedPath(), request.URL.RawQuery, operation.method, actionGatewayPath+operation.path, operation.query)
				}
				if operation.body != "" {
					payload, _ := io.ReadAll(request.Body)
					var got, want interface{}
					if json.Unmarshal(payload, &got) != nil || json.Unmarshal([]byte(operation.body), &want) != nil || !reflect.DeepEqual(got, want) {
						t.Errorf("body = %s, want %s", payload, operation.body)
					}
				}
				writer.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(writer, "{}")
			}))
			defer server.Close()
			client := NewClient(server.Client())
			client.BaseURL, _ = url.Parse(server.URL)
			service := reflect.ValueOf(client.ActionGateway).Elem().FieldByName(operation.resource)
			method := service.MethodByName(operation.name)
			if !method.IsValid() {
				t.Fatalf("missing %s.%s", operation.resource, operation.name)
			}
			args := []reflect.Value{reflect.ValueOf(ctx)}
			for _, arg := range operation.args {
				args = append(args, reflect.ValueOf(arg))
			}
			results := method.Call(args)
			if errValue := results[len(results)-1]; !errValue.IsNil() {
				t.Fatal(errValue.Interface())
			}
		})
	}
}

func TestActionGatewayEmptyPathArguments(t *testing.T) {
	client := NewClient(nil)
	ctx := context.Background()
	cases := []struct {
		name, argument string
		call           func() error
	}{
		{"tool slug", "slug", func() error { _, _, err := client.ActionGateway.Tools.GetHealth(ctx, "", nil); return err }},
		{"toolbelt name", "name", func() error { _, _, err := client.ActionGateway.Toolbelts.Get(ctx, "", nil); return err }},
		{"toolbelt provider", "provider", func() error {
			_, _, err := client.ActionGateway.Toolbelts.ListProviderTools(ctx, "belt", "", nil)
			return err
		}},
		{"view ID", "viewID", func() error { _, _, err := client.ActionGateway.OutputViews.Get(ctx, ""); return err }},
		{"server ref", "ref", func() error { _, _, err := client.ActionGateway.MCPServers.Get(ctx, ""); return err }},
		{"connection ID", "id", func() error { _, _, err := client.ActionGateway.Connections.Get(ctx, ""); return err }},
		{"provider credential ID", "id", func() error { _, _, err := client.ActionGateway.ProviderCredentials.Get(ctx, ""); return err }},
		{"updated provider credential ID", "id", func() error {
			_, _, err := client.ActionGateway.ProviderCredentials.Update(ctx, " ", &ActionGatewayProviderCredentialUpdateRequest{})
			return err
		}},
		{"deleted provider credential ID", "id", func() error { _, _, err := client.ActionGateway.ProviderCredentials.Delete(ctx, ""); return err }},
		{"provider credential create body", "body", func() error { _, _, err := client.ActionGateway.ProviderCredentials.Create(ctx, nil); return err }},
		{"provider credential update body", "body", func() error {
			_, _, err := client.ActionGateway.ProviderCredentials.Update(ctx, "cred", nil)
			return err
		}},
		{"session URN", "urn", func() error { _, err := client.ActionGateway.Sessions.Delete(ctx, ""); return err }},
		{"user ID", "userID", func() error { _, _, err := client.ActionGateway.Users.Get(ctx, ""); return err }},
		{"actor ID", "actorID", func() error { _, _, err := client.ActionGateway.ActorLimits.Get(ctx, ""); return err }},
		{"endpoint ID", "endpointID", func() error { _, _, err := client.ActionGateway.Endpoints.Get(ctx, ""); return err }},
		{"version endpoint ID", "endpointID", func() error { _, _, err := client.ActionGateway.Endpoints.ListVersions(ctx, "", nil); return err }},
		{"version ID", "versionID", func() error { _, _, err := client.ActionGateway.Endpoints.GetVersion(ctx, ""); return err }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var argumentError *ArgError
			if err := test.call(); !errors.As(err, &argumentError) || argumentError.arg != test.argument {
				t.Fatalf("error = %v, want argument %q", err, test.argument)
			}
		})
	}
}

func TestActionGatewayWireShapes(t *testing.T) {
	var session ActionGatewaySessionRecord
	if err := json.Unmarshal([]byte(`{"sessionUrn":"do:managed_agent_session:x","actorId":"alice","tools":{"references":[]},"owning_user_numeric_id":"18446744073709551615"}`), &session); err != nil {
		t.Fatal(err)
	}
	if session.ActorID != "alice" || session.OwningUserNumericID != "18446744073709551615" || session.Tools == nil || session.Tools.References == nil {
		t.Fatalf("unexpected session: %+v", session)
	}
	var server ActionGatewayMCPServer
	if err := json.Unmarshal([]byte(`{"serverRef":"docs","toolCount":3,"lastSyncedAt":"","oauth_authorization_ttl_seconds":"86400"}`), &server); err != nil {
		t.Fatal(err)
	}
	if server.ServerRef != "docs" || server.OAuthAuthorizationTTLSeconds != "86400" || server.ToolCount != 3 {
		t.Fatalf("unexpected MCP server: %+v", server)
	}
	for _, tools := range [][]string{nil, {}} {
		body, err := json.Marshal(ActionGatewaySessionCreateRequest{Name: "x", Tools: tools})
		if err != nil {
			t.Fatal(err)
		}
		if (tools == nil) == strings.Contains(string(body), `"tools"`) {
			t.Fatalf("tools selection not preserved: %s", body)
		}
	}
	for _, tools := range [][]string{nil, {}} {
		body, err := json.Marshal(ActionGatewayEndpointVersionSpec{Tools: tools})
		if err != nil {
			t.Fatal(err)
		}
		if (tools == nil) == strings.Contains(string(body), `"tools"`) {
			t.Fatalf("version tools selection not preserved: %s", body)
		}
	}
	body, err := json.Marshal(ActionGatewayEndpointCreateRequest{Name: "support-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), `"owning_user_id"`) || strings.Contains(string(body), `"is_default"`) {
		t.Fatalf("optional create owner fields not omitted: %s", body)
	}
	for _, options := range []interface{}{&ActionGatewayEndpointListOptions{}, &ActionGatewayEndpointSearchOptions{}} {
		path, err := addOptions(actionGatewayPath+"/endpoints", options)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(path, "owning_user_id") {
			t.Fatalf("optional owner filter not omitted: %s", path)
		}
	}
	var endpoint ActionGatewayEndpoint
	if err := json.Unmarshal([]byte(`{"id":"1b4d4e0f-9a7c-4d5b-8f3c-2a6e6e8f0a13","name":"support-agent","actor_id":"","owning_user_id":"owner-uuid","is_default":false,"is_user_default":true,"head_version":null,"insights":{"logs":true},"mcp_url":"https://actions.do-ai.run/mcp/endpoint/1b4d4e0f-9a7c-4d5b-8f3c-2a6e6e8f0a13","created_at":"2026-10-15T14:00:00Z","updated_at":"2026-10-15T14:00:00Z"}`), &endpoint); err != nil {
		t.Fatal(err)
	}
	if endpoint.Name != "support-agent" || endpoint.OwningUserID != "owner-uuid" || endpoint.IsDefault || !endpoint.IsUserDefault || endpoint.HeadVersion != nil || endpoint.Insights == nil || endpoint.Insights.Logs == nil || *endpoint.Insights.Logs != true || endpoint.CreatedAt == nil {
		t.Fatalf("unexpected endpoint: %+v", endpoint)
	}
	var version ActionGatewayEndpointVersion
	if err := json.Unmarshal([]byte(`{"id":"1b4d4e0f-9a7c-4d5b-8f3c-2a6e6e8f0a13.v2","endpoint_id":"1b4d4e0f-9a7c-4d5b-8f3c-2a6e6e8f0a13","version_number":2,"promoted_from_version_number":1,"actor_id":"alice","policy":{"defaultAction":"deny"},"tools":{"references":[{"kind":"tool","name":"exa_web_search","version":"1"}]},"network":{"vpcUuid":"5a4981aa-9653-4bd1-bef5-d6bff52042e4","region":"nyc3"},"mcp_url":"https://actions.do-ai.run/mcp/endpoint/1b4d4e0f-9a7c-4d5b-8f3c-2a6e6e8f0a13/version/9a7c2d5b-6e8f-4a13-8f3c-2a6e1b4d4e0f","created_at":"2026-10-15T14:00:00Z","updated_at":"2026-10-15T14:00:00Z"}`), &version); err != nil {
		t.Fatal(err)
	}
	if version.VersionNumber != 2 || version.PromotedFromVersionNumber != 1 || version.Policy.DefaultAction != "deny" || version.Tools == nil || version.Tools.References[0].Name != "exa_web_search" || version.Network.Region != "nyc3" {
		t.Fatalf("unexpected version: %+v", version)
	}
}

func TestActionGatewayResponseDecoding(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case actionGatewayPath + "/tools":
			_, _ = io.WriteString(writer, `{"version":"v1","tools":[{"toolSlug":"exa_web_search","inputSchema":{"type":"object"}}],"definitions":[{"toolId":"t1","reliability":{"maxOutputBytes":"2097152","retry":{"backoffPolicy":{"initialMs":"200","multiplier":2}}}}],"pagination":{"page":2,"per_page":20,"total":31}}`)
		case actionGatewayPath + "/toolbelts/belt":
			_, _ = io.WriteString(writer, `{"toolbelt":{"name":"belt","version":"2"},"tool_details":[{"tool_slug":"exa","version":1}],"next_page_token":"next"}`)
		case actionGatewayPath + "/mcp-servers/docs":
			_, _ = io.WriteString(writer, `{"mcpServer":{"serverRef":"docs","lastSyncedAt":"","createdAt":"2026-09-20T15:00:00Z","oauth_authorization_ttl_seconds":"86400"}}`)
		case actionGatewayPath + "/mcp-servers/docs/resync":
			writer.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(writer, `{"pending":true,"authorization":{"status":"requires_authorization","verification_code":"code"}}`)
		case actionGatewayPath + "/connections/id":
			_, _ = io.WriteString(writer, `{"connection":{"id":"id","owning_user_numeric_id":"18446744073709551615"},"authorization":{"connect_url":"https://cloud.digitalocean.com/connect","expires_at":"2026-09-20T15:00:00Z"}}`)
		case actionGatewayPath + "/output-views/one":
			_, _ = io.WriteString(writer, `{"view":{"view_id":"one","output_schema":{"type":"object","properties":{"answer":{"type":"string"}}},"audit":{"createdAt":"2026-09-20T15:00:00Z"}}}`)
		case actionGatewayPath + "/sessions":
			_, _ = io.WriteString(writer, `{"sessions":[{"sessionUrn":"urn:abc","policy":{"defaultAction":"ask"},"tools":{"references":[]}}],"pagination":{"page":1,"per_page":20,"total":1}}`)
		case actionGatewayPath + "/users/alice":
			_, _ = io.WriteString(writer, `{"user":{"user_id":"alice","sessions":[{"session_urn":"urn:abc"}],"connections":[{"credential_kind":"team_api_key"}]}}`)
		case actionGatewayPath + "/actors/alice/limits":
			_, _ = io.WriteString(writer, `{"configured_limits":[{"category":"LIMIT_CATEGORY_WEB_SEARCH_REQUESTS_PER_MINUTE","requests_per_minute":"10"}],"effective_limits":{"native_tool_calls_requests_per_minute":"600"}}`)
		default:
			t.Errorf("unexpected route %s", request.URL.Path)
		}
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.BaseURL, _ = url.Parse(server.URL)
	ctx := context.Background()
	tools, _, err := client.ActionGateway.Tools.List(ctx, nil)
	if err != nil || tools.Pagination.Total != 31 || tools.Tools[0].ToolSlug != "exa_web_search" || tools.Definitions[0].Reliability.MaxOutputBytes != "2097152" {
		t.Fatalf("tools = %+v, %v", tools, err)
	}
	belt, _, err := client.ActionGateway.Toolbelts.Get(ctx, "belt", nil)
	if err != nil || belt.NextPageToken != "next" || belt.ToolDetails[0].Version != 1 {
		t.Fatalf("toolbelt = %+v, %v", belt, err)
	}
	mcp, _, err := client.ActionGateway.MCPServers.Get(ctx, "docs")
	if err != nil || mcp.MCPServer.LastSyncedAt != "" || mcp.MCPServer.OAuthAuthorizationTTLSeconds != "86400" {
		t.Fatalf("MCP server = %+v, %v", mcp, err)
	}
	resync, response, err := client.ActionGateway.MCPServers.Resync(ctx, "docs", &ActionGatewayMCPServerResyncRequest{})
	if err != nil || response.StatusCode != http.StatusAccepted || !resync.Pending || resync.Authorization.VerificationCode != "code" {
		t.Fatalf("resync = %+v, %v", resync, err)
	}
	connection, _, err := client.ActionGateway.Connections.Get(ctx, "id")
	if err != nil || connection.Connection.OwningUserNumericID != "18446744073709551615" || connection.Authorization.ExpiresAt == nil {
		t.Fatalf("connection = %+v, %v", connection, err)
	}
	view, _, err := client.ActionGateway.OutputViews.Get(ctx, "one")
	if err != nil || view.View.Audit.CreatedAt == nil || !strings.Contains(string(view.View.OutputSchema), "answer") {
		t.Fatalf("view = %+v, %v", view, err)
	}
	sessions, _, err := client.ActionGateway.Sessions.List(ctx, nil)
	if err != nil || sessions.Pagination.Total != 1 || sessions.Sessions[0].Policy.DefaultAction != "ask" {
		t.Fatalf("sessions = %+v, %v", sessions, err)
	}
	user, _, err := client.ActionGateway.Users.Get(ctx, "alice")
	if err != nil || user.User.Sessions[0].SessionURN != "urn:abc" {
		t.Fatalf("user = %+v, %v", user, err)
	}
	limits, _, err := client.ActionGateway.ActorLimits.Get(ctx, "alice")
	if err != nil || limits.ConfiguredLimits[0].RequestsPerMinute != "10" || limits.EffectiveLimits.NativeToolCallsRequestsPerMinute != "600" {
		t.Fatalf("limits = %+v, %v", limits, err)
	}
}

func TestActionGatewayProviderCredentialWireShapes(t *testing.T) {
	updates := []struct {
		name string
		body ActionGatewayProviderCredentialUpdateRequest
		want string
	}{
		{"rename", ActionGatewayProviderCredentialUpdateRequest{DisplayName: "Renamed"}, `{"display_name":"Renamed"}`},
		{"rotate key", ActionGatewayProviderCredentialUpdateRequest{APIKey: "key"}, `{"api_key":"key"}`},
		{"set base URL", ActionGatewayProviderCredentialUpdateRequest{BaseURL: PtrTo("https://api.example.com")}, `{"base_url":"https://api.example.com"}`},
		{"clear base URL", ActionGatewayProviderCredentialUpdateRequest{BaseURL: PtrTo("")}, `{"base_url":""}`},
		{"share", ActionGatewayProviderCredentialUpdateRequest{ReusableByTeam: true}, `{"reusable_by_team":true}`},
		{"parameters", ActionGatewayProviderCredentialUpdateRequest{CredentialParameters: map[string]interface{}{"subdomain": "example"}}, `{"credential_parameters":{"subdomain":"example"}}`},
	}
	for _, update := range updates {
		t.Run(update.name, func(t *testing.T) {
			body, err := json.Marshal(update.body)
			if err != nil {
				t.Fatal(err)
			}
			if string(body) != update.want {
				t.Fatalf("body = %s, want %s", body, update.want)
			}
		})
	}

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.Method + " " + request.URL.Path {
		case "GET " + actionGatewayProviderCredentialsPath:
			_, _ = io.WriteString(writer, `{"credentials":[{"id":"cred","provider":"github","display_name":"Production","kind":"PROVIDER_CREDENTIAL_KIND_OAUTH_CLIENT","status":"PROVIDER_CREDENTIAL_STATUS_ACTIVE","base_url":"","created_at":"2026-11-01T12:00:00Z","updated_at":"2026-11-01T13:00:00Z","reusable_by_team":true,"scope":"team","redirect_url":"https://app.example.com/oauth/callback","discovery":{"status":"pending","consented_at":null,"authorization_url":"https://cloud.digitalocean.com/authorize"}}]}`)
		case "DELETE " + actionGatewayProviderCredentialsPath + "/cred":
			_, _ = io.WriteString(writer, `{"credential":{"id":"cred","provider":"linear","kind":"PROVIDER_CREDENTIAL_KIND_API_KEY","status":"PROVIDER_CREDENTIAL_STATUS_DELETED","owning_user_id":"user","reusable_by_team":false,"scope":"user"},"revoked_connections":2}`)
		default:
			t.Errorf("unexpected request %s %s", request.Method, request.URL.Path)
		}
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.BaseURL, _ = url.Parse(server.URL)
	ctx := context.Background()

	list, _, err := client.ActionGateway.ProviderCredentials.List(ctx, nil)
	if err != nil || len(list.Credentials) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	credential := list.Credentials[0]
	if credential.ID != "cred" || credential.Provider != "github" || credential.DisplayName != "Production" ||
		credential.Kind != ActionGatewayProviderCredentialKindOAuthClient || credential.Status != ActionGatewayProviderCredentialStatusActive ||
		!credential.ReusableByTeam || credential.Scope != "team" || credential.RedirectURL != "https://app.example.com/oauth/callback" ||
		credential.CreatedAt == nil || credential.UpdatedAt == nil || !credential.UpdatedAt.After(credential.CreatedAt.Time) {
		t.Fatalf("unexpected credential: %+v", credential)
	}
	if credential.Discovery == nil || credential.Discovery.Status != "pending" || credential.Discovery.ConsentedAt != nil ||
		credential.Discovery.AuthorizationURL != "https://cloud.digitalocean.com/authorize" {
		t.Fatalf("unexpected discovery: %+v", credential.Discovery)
	}

	deleted, _, err := client.ActionGateway.ProviderCredentials.Delete(ctx, "cred")
	if err != nil || deleted.RevokedConnections != 2 || deleted.Credential == nil ||
		deleted.Credential.Status != ActionGatewayProviderCredentialStatusDeleted || deleted.Credential.OwningUserID != "user" ||
		deleted.Credential.Discovery != nil {
		t.Fatalf("delete = %+v, %v", deleted, err)
	}
}

func TestActionGatewayToolsListVersionsDecodesChangelog(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.EscapedPath() != actionGatewayPath+"/tools/a%2Fb/versions" {
			t.Errorf("path = %s", request.URL.EscapedPath())
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(writer, `{"versions":[{"tool_slug":"exa","version":"v2","released_at":"2026-11-12T09:30:00Z","latest":true,"previous_version":"v1","breaking":true,"changes":[{"type":"requiredScopesAdded","values":["read"],"breaking":true}]}],"next_page_token":"n"}`)
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.BaseURL, _ = url.Parse(server.URL)
	got, _, err := client.ActionGateway.Tools.ListVersions(context.Background(), "a/b", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := ActionGatewayToolVersionRelease{ToolSlug: "exa", Version: "v2", ReleasedAt: got.Versions[0].ReleasedAt, Latest: true, PreviousVersion: "v1", Breaking: true, Changes: []ActionGatewayToolVersionChange{{Type: "requiredScopesAdded", Values: []string{"read"}, Breaking: true}}}
	if len(got.Versions) != 1 || !reflect.DeepEqual(got.Versions[0], want) || got.NextPageToken != "n" || got.Versions[0].ReleasedAt == nil {
		t.Fatalf("response = %+v", got)
	}
}

func TestActionGatewayConnectionProviderData(t *testing.T) {
	for _, metadata := range []string{"", `{}`, `{"workspace":{"id":9007199254740993},"decimal":1.2300}`} {
		t.Run(metadata, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				body := `{"connection":{"id":"fixture"`
				if metadata != "" {
					body += `,"provider_data":` + metadata
				}
				_, _ = io.WriteString(w, body+`}}`)
			}))
			defer server.Close()
			client := NewClient(server.Client())
			client.BaseURL, _ = url.Parse(server.URL)
			response, _, err := client.ActionGateway.Connections.Get(context.Background(), "fixture")
			if err != nil {
				t.Fatal(err)
			}
			if string(response.Connection.ProviderData) != metadata {
				t.Fatalf("provider data = %s, want %s", response.Connection.ProviderData, metadata)
			}
		})
	}
}

func TestActionGatewayConnectionListProviderData(t *testing.T) {
	const metadata = `{"scope":"read","token_type":"Bearer","workspace":{"id":9007199254740993}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"connections":[{"id":"fixture","provider_data":`+metadata+`},{"id":"absent"}]}`)
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.BaseURL, _ = url.Parse(server.URL)
	response, _, err := client.ActionGateway.Connections.List(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Connections) != 2 || string(response.Connections[0].ProviderData) != metadata || response.Connections[1].ProviderData != nil {
		t.Fatalf("unexpected connection metadata: %+v", response.Connections)
	}
}
