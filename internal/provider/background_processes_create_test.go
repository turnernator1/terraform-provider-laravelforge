package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const forgeWorker = `{"data": {"id": "77", "type": "backgroundProcesses", "attributes": {
  "command": "php artisan queue:work", "user": "forge",
  "directory": "/home/forge/report.example.com/current", "processes": 1,
  "status": "installing", "created_at": "2026-12-08T01:00:00.000000Z"
}}}`

// Creating a worker applies without unknown values left in state, keeps the
// configured name although Forge's response has none (it also omits startsecs,
// stopsignal and stopwaitsecs, as the real API does), and then plans no changes.
func TestBackgroundProcessesCreate(t *testing.T) {
	var created atomic.Bool
	forge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /orgs/example/servers/292302/background-processes":
			if created.Load() {
				_, _ = w.Write([]byte(`{"data": [{"id": "77", "type": "backgroundProcesses", "attributes": {"name": "queue-worker"}}]}`))
			} else {
				_, _ = w.Write([]byte(`{"data": []}`))
			}
		case "POST /orgs/example/servers/292302/background-processes":
			created.Store(true)
			w.WriteHeader(http.StatusAccepted)
		case "GET /orgs/example/servers/292302/background-processes/77":
			_, _ = w.Write([]byte(forgeWorker))
		case "DELETE /orgs/example/servers/292302/background-processes/77":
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

resource "laravelforge_background_processes" "queue" {
  organization = "example"
  server       = 292302
  name         = "queue-worker"
  user         = "forge"
  directory    = "/home/forge/report.example.com/current"
  command      = "php artisan queue:work"
  processes    = 1
}
`, forge.URL)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config, Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("laravelforge_background_processes.queue", "id", "77"),
				resource.TestCheckResourceAttr("laravelforge_background_processes.queue", "name", "queue-worker"),
			)},
			{Config: config, PlanOnly: true},
		},
	})
}
