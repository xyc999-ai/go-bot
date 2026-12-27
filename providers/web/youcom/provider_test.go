package youcom

import (
	"testing"

	api "go-bot/thirdparty/youcom"
	"go-bot/web"
)

func TestNewPicksTheEndpointByKey(t *testing.T) {
	for _, tc := range []struct{ key, endpoint string }{
		{"", api.MCPEndpoint},
		{"fixture-secret", api.Endpoint},
	} {
		provider, err := New(web.Options{APIKey: tc.key})
		if err != nil {
			t.Fatal(err)
		}
		if got := provider.(*Provider).endpoint; got != tc.endpoint {
			t.Errorf("key %q: endpoint %q, want %q", tc.key, got, tc.endpoint)
		}
	}
	if api.MCPEndpoint != "https://api.you.com/mcp/free" || api.Endpoint != "https://ydc-index.io/v1/search" {
		t.Fatal("You.com endpoints changed")
	}
}
