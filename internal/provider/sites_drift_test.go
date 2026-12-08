package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// A change made in Forge (push to deploy turned on in its UI) shows up as drift
// in the next plan, apply puts it back through the update endpoint, and the plan
// after that is empty.
func TestSitesPushToDeployDrift(t *testing.T) {
	var mu sync.Mutex
	quickDeploy, created := false, false
	site := func() string {
		mu.Lock()
		defer mu.Unlock()
		return fmt.Sprintf(`{"data": {"id": "2505182", "type": "sites", "attributes": {
  "name": "report.example.com", "status": "installed", "user": "forge",
  "php_version": "PHP 8.4", "quick_deploy": %t, "isolated": false,
  "repository": {"provider": "GitHub", "url": "https://github.com/example/report", "branch": "main", "status": "installed"},
  "zero_downtime_deployments": false, "app_type": "Laravel"
}}}`, quickDeploy)
	}

	forge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /orgs/example/servers/292302/sites":
			mu.Lock()
			c := created
			mu.Unlock()
			if c {
				_, _ = w.Write([]byte(`{"data": [{"id": "2505182", "type": "sites", "attributes": {"name": "report.example.com"}}]}`))
			} else {
				_, _ = w.Write([]byte(`{"data": []}`))
			}
		case "POST /orgs/example/servers/292302/sites":
			mu.Lock()
			created = true
			mu.Unlock()
			w.WriteHeader(http.StatusAccepted)
		case "GET /orgs/example/sites/2505182":
			_, _ = w.Write([]byte(site()))
		case "PUT /orgs/example/servers/292302/sites/2505182":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if v, ok := body["push_to_deploy"].(bool); ok {
				mu.Lock()
				quickDeploy = v
				mu.Unlock()
			}
			w.WriteHeader(http.StatusAccepted)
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
  php_version                   = "php84"
  install_composer_dependencies = true
  zero_downtime_deployments     = false
  push_to_deploy                = false
  is_isolated                   = false
}
`, forge.URL)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config},
			{
				// Someone turns push to deploy on in Forge's UI.
				PreConfig: func() { mu.Lock(); quickDeploy = true; mu.Unlock() },
				Config:    config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("laravelforge_sites.report", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr("laravelforge_sites.report", "push_to_deploy", "false"),
			},
			{Config: config, PlanOnly: true}, // drift corrected: nothing left to change
		},
	})
	mu.Lock()
	defer mu.Unlock()
	if quickDeploy {
		t.Error("apply did not turn push to deploy back off in Forge")
	}
}
