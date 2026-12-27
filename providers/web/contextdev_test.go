package webproviders

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-bot/harness/tools"
	"go-bot/web"
)

func TestContextDevWebSearchTool(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Query string
			Limit int
			Index struct {
				ID         string
				Highlights struct{ MaxCharacters int }
			}
		}
		if r.Method != "POST" || r.URL.RequestURI() != "/v1/search" || r.Header.Get("Authorization") != "Bearer fixture-secret" ||
			json.NewDecoder(r.Body).Decode(&in) != nil || in.Query != "fixture query" || in.Limit != 10 ||
			in.Index.ID != "web" || in.Index.Highlights.MaxCharacters != 800 {
			t.Error("unexpected Context.dev request")
		}
		io.WriteString(w, `{"results":[{"url":"javascript:bad"},{"url":"https://example.org/page","title":"Page","description":"Description","highlights":["First","Second"],"published_at":"2026-01-02T00:00:00Z"},{"url":"https://example.org/other","description":"Fallback","highlights":[]}]}`)
	}))
	defer server.Close()
	provider, err := New("contextdev", web.Options{APIKey: "fixture-secret", BaseURL: server.URL + "/v1/search"})
	if err != nil {
		t.Fatal(err)
	}
	text, meta, err := (tools.WebSearch{Searcher: provider}).ExecutePresented(t.Context(), json.RawMessage(`{"queries":[" fixture query "]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"https://example.org/page", "First Second", "2026-01-02", "Fallback"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in search output", want)
		}
	}
	if strings.Contains(text, "javascript:") || !strings.Contains(string(meta), "Description") || strings.Contains(string(meta), "First") {
		t.Error("unexpected search source metadata")
	}
}

func TestContextDevSearchFailures(t *testing.T) {
	for _, key := range []string{"", " bad", "bad\nkey", "${MISSING}", strings.Repeat("x", 4097)} {
		if _, err := New("contextdev", web.Options{APIKey: key}); err == nil {
			t.Error("invalid key accepted")
		}
	}
	for _, tc := range []struct {
		status     int
		body, code string
	}{
		{200, `{"results":[]}`, ""},
		{200, `{"results":null}`, "WEB_PROVIDER_FAILED"},
		{200, `{"results":`, "WEB_PROVIDER_FAILED"},
		{401, "fixture-secret", "WEB_PROVIDER_AUTH"},
		{402, "fixture-secret", "WEB_PROVIDER_QUOTA"},
		{429, "fixture-secret", "WEB_PROVIDER_RATE_LIMIT"},
		{503, "fixture-secret", "WEB_PROVIDER_FAILED"},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			io.WriteString(w, tc.body)
		}))
		p, err := New("contextdev", web.Options{APIKey: "fixture-secret", BaseURL: server.URL})
		if err != nil {
			server.Close()
			t.Fatal(err)
		}
		result, err := p.Search(t.Context(), web.SearchRequest{Query: "fixture"})
		server.Close()
		if tc.code == "" {
			if err != nil || len(result.Sources) != 0 {
				t.Error("empty result treated as failure")
			}
		} else if !isWebError(err, tc.code) || strings.Contains(err.Error(), "fixture-secret") {
			t.Errorf("incorrect error for HTTP %d", tc.status)
		}
	}
}

func TestContextDevSearchRejectsInvalidQueriesAndCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected search") }))
	defer server.Close()
	p, err := New("contextdev", web.Options{APIKey: "fixture-secret", BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"  ", strings.Repeat("é", 501)} {
		if _, err := p.Search(t.Context(), web.SearchRequest{Query: query}); !isWebError(err, "WEB_INVALID_QUERY") {
			t.Error("invalid query accepted")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.Search(ctx, web.SearchRequest{Query: "fixture"}); !isWebError(err, "WEB_ABORTED") {
		t.Error("cancellation lost")
	}
}
