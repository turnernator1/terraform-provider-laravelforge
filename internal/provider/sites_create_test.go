package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Creating a custom-domain site sends allow_wildcard_subdomains as a JSON
// boolean (Forge rejects the string "false"), applies without unknown values
// left in state, and then plans no changes.
func TestSitesCreateCustomDomain(t *testing.T) {
	var created atomic.Bool
	forge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /orgs/example/servers/292302/sites":
			if created.Load() {
				_, _ = w.Write([]byte(`{"data": [{"id": "2505182", "type": "sites", "attributes": {"name": "report.example.com"}}]}`))
			} else {
				_, _ = w.Write([]byte(`{"data": []}`))
			}
		case "POST /orgs/example/servers/292302/sites":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode create body: %s", err)
			}
			if v, ok := body["allow_wildcard_subdomains"].(bool); !ok || v {
				t.Errorf("allow_wildcard_subdomains = %#v, want JSON false", body["allow_wildcard_subdomains"])
			}
			if body["www_redirect_type"] != "none" || body["domain_mode"] != "custom" || body["name"] != "report.example.com" {
				t.Errorf("unexpected create body: %v", body)
			}
			created.Store(true)
			w.WriteHeader(http.StatusAccepted)
		case "GET /orgs/example/sites/2505182":
			_, _ = w.Write([]byte(forgeSite))
		case "DELETE /orgs/example/servers/292302/sites/2505182":
			w.WriteHeader(http.StatusAccepted)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer forge.Close()

	config := fmt.Sprintf(`
provider "laravelforge" {
  endpoint  = %q
  api_token = "test"
}

resource "laravelforge_sites" "report" {
  organization                  = "example"
  server                        = "292302"
  type                          = "laravel"
  name                          = "report.example.com"
  domain_mode                   = "custom"
  www_redirect_type             = "none"
  allow_wildcard_subdomains     = "false"
  source_control_provider       = "github"
  repository                    = "example/report"
  branch                        = "main"
  php_version                   = "php85"
  install_composer_dependencies = true
  zero_downtime_deployments     = false
  push_to_deploy                = true
  is_isolated                   = false
}
`, forge.URL)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  resource.TestCheckResourceAttr("laravelforge_sites.report", "id", "2505182"),
			},
			{
				Config:   config,
				PlanOnly: true, // fails if the second plan wants any change
			},
		},
	})
}
