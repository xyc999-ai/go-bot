package tinyfish

import (
	"testing"

	api "go-bot/thirdparty/tinyfish"
	"go-bot/web"
)

func TestNewUsesTheSearchEndpoint(t *testing.T) {
	provider, err := New(web.Options{APIKey: "fixture-secret"})
	if err != nil {
		t.Fatal(err)
	}
	if got := provider.(*Provider).endpoint; got != api.Endpoint {
		t.Errorf("endpoint %q, want %q", got, api.Endpoint)
	}
	if api.Endpoint != "https://api.search.tinyfish.ai/" || api.MaxResults != 10 || api.ClientName != "go-bot" {
		t.Fatal("TinySearch endpoint, result cap or client name changed")
	}
}
