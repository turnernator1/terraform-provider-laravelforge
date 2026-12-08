package resource_region_vpcs

import (
	"encoding/json"
	"testing"
)

// Forge returns subnets as an array; decoding must not fail (it left a created VPC untracked).
func TestRegionVpcDataSubnetsArray(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`{"id":"c7ae","attributes":{"name":"v","cidr_block":null,"subnets":[]}}`, "[]"},
		{`{"id":"c7ae","attributes":{"name":"v","subnets":[{"id":"s1"}]}}`, `[{"id":"s1"}]`},
	} {
		var d regionVpcData
		if err := json.Unmarshal([]byte(tc.body), &d); err != nil {
			t.Fatalf("unmarshal %s: %s", tc.body, err)
		}
		var m RegionVpcsModel
		d.apply(&m)
		if m.Subnets.ValueString() != tc.want || m.VpcId.ValueString() != "c7ae" {
			t.Errorf("got subnets %q vpc_id %q", m.Subnets.ValueString(), m.VpcId.ValueString())
		}
	}
	var d regionVpcData
	_ = json.Unmarshal([]byte(`{"id":"x","attributes":{"name":"v"}}`), &d)
	var m RegionVpcsModel
	d.apply(&m)
	if !m.Subnets.IsNull() {
		t.Errorf("missing subnets should be null, got %q", m.Subnets.ValueString())
	}
}
