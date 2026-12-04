package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-bot/internal/config"
	"go-bot/internal/spacemarket"
)

func TestSpaceMarketOnlyProxiesToAccountHost(t *testing.T) {
	calls := 0
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get(UserHeader) != "" || r.Header.Get("Authorization") != "Bearer fixture" || r.URL.Query().Has("userId") {
			t.Error("invalid account/Host routing", r.Header, r.URL)
		}
		_, _ = w.Write([]byte(`{"hostOwned":true}`))
	}))
	defer host.Close()
	m := New(config.Default(), nil, &memoryStore{records: map[string]Account{"alice": {DesiredState: running, HostID: "a", HostEndpoint: host.URL, HostToken: "fixture"}}})
	m.SpaceCatalogURL = "http://invalid.example/controller-must-not-fetch"
	for _, r := range []struct{ method, path, body string }{
		{"GET", spacemarket.Path, ""}, {"POST", spacemarket.Path + "/trip/install", `{"language":"en"}`},
		{"GET", spacemarket.Path + "/trip/assets/cover.png?userId=alice", ""},
	} {
		req := httptest.NewRequest(r.method, r.path, strings.NewReader(r.body))
		if !strings.Contains(r.path, "userId=") {
			req.Header.Set(UserHeader, "alice")
		}
		w := httptest.NewRecorder()
		m.Handler().ServeHTTP(w, req)
		if w.Code != 200 || w.Body.String() != `{"hostOwned":true}` {
			t.Fatal(w.Code, w.Body)
		}
	}
	if calls != 3 || m.spec("alice", Account{}).Environment["GO_BOT_SPACE_CATALOG_URL"] != m.SpaceCatalogURL {
		t.Fatal(calls, "catalog config not forwarded")
	}
	for _, r := range []struct{ method, path, account string }{
		{"GET", spacemarket.Path + "?userId=alice", ""},
		{"POST", spacemarket.Path + "/trip/install?userId=alice", ""},
		{"GET", spacemarket.Path + "/trip/assets/cover.png?userId=alice", "bob"},
	} {
		req := httptest.NewRequest(r.method, r.path, nil)
		req.Header.Set(UserHeader, r.account)
		w := httptest.NewRecorder()
		m.Handler().ServeHTTP(w, req)
		if w.Code != 400 {
			t.Fatal(r, w.Code)
		}
	}
}
