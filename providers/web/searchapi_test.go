package webproviders

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go-bot/harness/tools"
	"go-bot/web"
)

const searchapiFixture = `{"search_metadata":{"status":"Success"},"organic_results":[{"link":"javascript:invalid","title":"Bad"},{"title":"No address","snippet":"Skipped"},{"link":"https://www.google.com/goto?url=CAES","link_token":"token","title":"Fixture","domain":"example.com","snippet":"Relevant source text","date":"Nov 1, 2026"},{"link":"https://example.com/direct","title":"Direct","domain":"example.com","snippet":"","date":"2 days ago"},{"link":"https://example.com/overflow"}]}`

func checkSearchApiRequest(t *testing.T, r *http.Request) {
	t.Helper()
	body, _ := io.ReadAll(r.Body)
	query := r.URL.Query()
	if r.Method != http.MethodGet || r.URL.Path != "/api/v1/search" || len(body) != 0 {
		t.Error("unexpected SearchApi search wire request")
		return
	}
	if r.Header.Get("Authorization") != "Bearer fixture-secret" || query.Get("engine") != "google" || query.Get("q") != "fixture query" || len(query) != 2 {
		t.Errorf("incorrect SearchApi search request: %s", r.URL.RawQuery)
	}
	if strings.Contains(r.URL.String(), "fixture-secret") {
		t.Error("key was put into the URL")
	}
}

func TestSearchApiIsRegisteredAsAKeyedProvider(t *testing.T) {
	if Default != "deepseek" || KeyOptional("searchapi") {
		t.Fatal("SearchApi must stay opt-in and keyed")
	}
	for _, entry := range Catalog() {
		if entry.ID == "searchapi" && entry.Name == "SearchApi" && !entry.KeyOptional {
			return
		}
	}
	t.Fatal("SearchApi is missing from the catalog")
}

func TestSearchApiSearchRequestAndToolProjection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkSearchApiRequest(t, r)
		io.WriteString(w, searchapiFixture)
	}))
	defer server.Close()
	provider, err := New("searchapi", web.Options{BaseURL: server.URL + "/api/v1/search", APIKey: "fixture-secret"})
	if err != nil || provider.Name() != "searchapi" {
		t.Fatalf("construct SearchApi search provider: %v", err)
	}
	result, err := provider.Search(t.Context(), web.SearchRequest{Query: " fixture\nquery ", MaxResults: 2})
	if err != nil || len(result.Sources) != 2 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	source := result.Sources[0]
	if source.URL != "https://www.google.com/goto?url=CAES" || source.Title == nil || *source.Title != "Fixture (example.com)" || source.Snippet == nil || *source.Snippet != "Relevant source text" || source.Summary != nil || source.PublishedAt == nil || *source.PublishedAt != "2026-11-01" || result.Content != nil {
		t.Fatalf("source normalization lost data: %+v", source)
	}
	source = result.Sources[1]
	if source.URL != "https://example.com/direct" || source.Title == nil || *source.Title != "Direct" || source.Snippet != nil || source.PublishedAt != nil {
		t.Fatalf("direct link was not kept as returned: %+v", source)
	}

	text, _, err := (tools.WebSearch{Searcher: provider}).ExecutePresented(t.Context(), json.RawMessage(`{"queries":["fixture query"]}`))
	if err != nil || !strings.Contains(text, "[Fixture (example.com)](https://www.google.com/goto?url=CAES) — Relevant source text (2026-11-01)") || !strings.Contains(text, "https://example.com/overflow") {
		t.Fatalf("unexpected tool projection: %s (%v)", text, err)
	}
}

func TestSearchApiSearchErrorsAndEmptyResults(t *testing.T) {
	for _, tc := range []struct {
		status      int
		reply, code string
	}{
		{200, `{"search_metadata":{"status":"Success"},"error":"Google didn't return any results."}`, ""},
		{200, `{"error":"Google didn't return any results."}`, ""},
		{200, `{"search_metadata":{"status":"Success"}}`, ""},
		{200, `{"search_metadata":{},"organic_results":[]}`, ""},
		// These must not read as no results.
		{200, `{"search_metadata":{"status":"Success"},"error":"fixture-secret"}`, "WEB_PROVIDER_FAILED"},
		{200, `{"search_metadata":{"status":"Error"}}`, "WEB_PROVIDER_FAILED"},
		{200, `{"search_metadata":{"status":"Error"},"organic_results":[{"link":"https://example.com"}]}`, "WEB_PROVIDER_FAILED"},
		{200, `{"search_metadata":{"status":"Success"},"organic_results":[{"link":"javascript:invalid"},{"title":"No address"}]}`, "WEB_PROVIDER_FAILED"},
		{200, `{}`, "WEB_PROVIDER_FAILED"}, {200, `{"organic_results":[]}`, "WEB_PROVIDER_FAILED"},
		{200, `{"organic_results":{}}`, "WEB_PROVIDER_FAILED"}, {200, `{"organic_results":`, "WEB_PROVIDER_FAILED"},
		{400, `{"error":"fixture-secret"}`, "WEB_PROVIDER_FAILED"},
		{401, `{"error":"Invalid API key. fixture-secret"}`, "WEB_PROVIDER_AUTH"},
		{403, `{"error":"fixture-secret"}`, "WEB_PROVIDER_AUTH"},
		{429, `{"error":"fixture-secret"}`, "WEB_PROVIDER_RATE_LIMIT"},
		{500, `{}`, "WEB_PROVIDER_FAILED"}, {503, `fixture-secret`, "WEB_PROVIDER_FAILED"},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			checkSearchApiRequest(t, r)
			w.WriteHeader(tc.status)
			io.WriteString(w, tc.reply)
		}))
		p, err := New("searchapi", web.Options{BaseURL: server.URL + "/api/v1/search", APIKey: "fixture-secret"})
		if err != nil {
			server.Close()
			t.Fatal(err)
		}
		result, err := p.Search(t.Context(), web.SearchRequest{Query: "fixture query"})
		server.Close()
		if tc.code == "" {
			if err != nil || result.Sources == nil || len(result.Sources) != 0 {
				t.Fatalf("%s: empty response=%+v err=%v", tc.reply, result, err)
			}
			continue
		}
		if !isWebError(err, tc.code) || strings.Contains(err.Error(), "fixture-secret") {
			t.Fatalf("HTTP %d %s: error=%v", tc.status, tc.reply, err)
		}
	}
}

func TestSearchApiSearchValidationCancellationRedirectAndSizeLimit(t *testing.T) {
	for _, key := range []string{"", " bad", "bad\nkey", "bad key", "bad\u00a0key", "bad…", "bad\x7fkey", strings.Repeat("x", 4097)} {
		if _, err := New("searchapi", web.Options{APIKey: key}); err == nil || key != "" && strings.Contains(err.Error(), key) {
			t.Fatalf("invalid key accepted or exposed: %v", err)
		}
	}
	var calls atomic.Int32
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer empty.Close()
	p, _ := New("searchapi", web.Options{BaseURL: empty.URL, APIKey: "fixture-secret"})
	if _, err := p.Search(t.Context(), web.SearchRequest{Query: " \n "}); calls.Load() != 0 || !isWebError(err, "WEB_INVALID_QUERY") {
		t.Fatalf("blank query reached upstream: %v", err)
	}

	var followed atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { followed.Add(1) }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	p, _ = New("searchapi", web.Options{BaseURL: redirect.URL, APIKey: "fixture-secret"})
	if _, err := p.Search(t.Context(), web.SearchRequest{Query: "fixture"}); err == nil || followed.Load() != 0 {
		t.Fatal("credential redirect was followed")
	}

	for _, size := range []int{4 << 20, (4 << 20) + 1} {
		prefix, suffix := `{"organic_results":[{"link":"https://example.com/large","snippet":"`, `"}]}`
		reply := prefix + strings.Repeat("x", size-len(prefix)-len(suffix)) + suffix
		large := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, reply) }))
		p, _ = New("searchapi", web.Options{BaseURL: large.URL, APIKey: "fixture-secret"})
		result, err := p.Search(t.Context(), web.SearchRequest{Query: "fixture"})
		large.Close()
		if size > 4<<20 {
			if !isWebError(err, "WEB_PROVIDER_FAILED") {
				t.Fatalf("oversized response accepted: %v", err)
			}
		} else if err != nil || len(result.Sources) != 1 {
			t.Fatalf("response at the size limit rejected: %v", err)
		}
	}

	started := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	}))
	defer slow.Close()
	p, _ = New("searchapi", web.Options{BaseURL: slow.URL, APIKey: "fixture-secret"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() { _, err := p.Search(ctx, web.SearchRequest{Query: "fixture"}); result <- err }()
	<-started
	cancel()
	select {
	case err := <-result:
		if !isWebError(err, "WEB_ABORTED") {
			t.Fatalf("cancellation=%v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("request did not cancel")
	}
}
