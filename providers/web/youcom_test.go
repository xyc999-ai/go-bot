package webproviders

import (
	"context"
	"encoding/json"
	"fmt"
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

const youcomResults = `{"metadata":{"query":"fixture query"},"results":{"web":[{"url":"javascript:invalid","title":"Bad"},{"title":"Fixture","url":"https://example.com/report","description":"Relevant source text","snippets":["Longer passage"],"page_age":"2026-11-18T00:00:00"},{"title":"Snippets only","url":"https://example.com/snippets","description":"","snippets":["First snippet","Second snippet"]},{"url":"https://example.com/overflow","description":"x"}]}}`

// youcomRPC wraps a search payload the way the keyless MCP server does.
func youcomRPC(payload string) string {
	text, _ := json.Marshal(payload)
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":%s}],"isError":false}}`, text)
}

func checkYoucomMCPRequest(t *testing.T, r *http.Request, count int) {
	t.Helper()
	var body struct {
		JSONRPC string `json:"jsonrpc"`
		Method  string `json:"method"`
		Params  struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		} `json:"params"`
	}
	if r.Method != http.MethodPost || r.URL.Path != "/mcp/free" || r.URL.RawQuery != "" || r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&body) != nil {
		t.Error("unexpected You.com MCP wire request")
		return
	}
	if r.Header.Get("Accept") != "application/json, text/event-stream" || r.Header.Get("X-API-Key") != "" || r.Header.Get("Authorization") != "" {
		t.Errorf("incorrect keyless You.com headers: accept=%q", r.Header.Get("Accept"))
	}
	args := body.Params.Arguments
	if body.JSONRPC != "2.0" || body.Method != "tools/call" || body.Params.Name != "you-search" || args["query"] != "fixture query" || args["count"] != float64(count) || len(args) != 2 {
		t.Errorf("incorrect You.com MCP request: %+v", body)
	}
}

func checkYoucomRESTRequest(t *testing.T, r *http.Request, key string, count int) {
	t.Helper()
	var body map[string]any
	if r.Method != http.MethodPost || r.URL.Path != "/v1/search" || r.URL.RawQuery != "" || r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&body) != nil {
		t.Error("unexpected You.com REST wire request")
		return
	}
	if r.Header.Get("X-API-Key") != key || r.Header.Get("Authorization") != "" {
		t.Errorf("incorrect keyed You.com headers: key=%q", r.Header.Get("X-API-Key"))
	}
	if body["query"] != "fixture query" || body["count"] != float64(count) || len(body) != 2 {
		t.Errorf("incorrect You.com REST request: %+v", body)
	}
	if strings.Contains(string(mustJSON(t, body)), key) {
		t.Error("key was put into the body")
	}
}

func TestYoucomKeylessMCPSearchAndToolProjection(t *testing.T) {
	for _, sse := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			checkYoucomMCPRequest(t, r, 2)
			reply := youcomRPC(youcomResults)
			if sse {
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprintf(w, "event: message\ndata: %s\n\n", reply)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, reply)
		}))
		provider, err := New("youcom", web.Options{BaseURL: server.URL + "/mcp/free"})
		if err != nil || provider.Name() != "youcom" {
			server.Close()
			t.Fatalf("construct keyless You.com search provider: %v", err)
		}
		result, err := provider.Search(t.Context(), web.SearchRequest{Query: " fixture\nquery ", MaxResults: 2})
		server.Close()
		if err != nil || len(result.Sources) != 2 {
			t.Fatalf("sse=%v result=%+v err=%v", sse, result, err)
		}
		source := result.Sources[0]
		if source.URL != "https://example.com/report" || source.Title == nil || *source.Title != "Fixture" || source.Snippet != nil || source.Summary == nil || *source.Summary != "Relevant source text" || source.PublishedAt == nil || *source.PublishedAt != "2026-11-18T00:00:00" || result.Content != nil {
			t.Fatalf("sse=%v source normalization lost data: %+v", sse, source)
		}
		if second := result.Sources[1]; second.Summary == nil || *second.Summary != "First snippet" || second.PublishedAt != nil {
			t.Fatalf("sse=%v snippet fallback lost: %+v", sse, second)
		}
	}

	tool := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, youcomRPC(youcomResults))
	}))
	defer tool.Close()
	p, _ := New("youcom", web.Options{BaseURL: tool.URL})
	text, _, err := (tools.WebSearch{Searcher: p}).ExecutePresented(t.Context(), json.RawMessage(`{"queries":["fixture query"]}`))
	if err != nil || !strings.Contains(text, "https://example.com/report") || !strings.Contains(text, "Relevant source text") || !strings.Contains(text, "untrusted") {
		t.Fatalf("unexpected tool projection: %s (%v)", text, err)
	}
}

func TestYoucomKeylessMCPPrefersStructuredContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkYoucomMCPRequest(t, r, 10)
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"not json"}],"structuredContent":%s,"isError":false}}`, youcomResults)
	}))
	defer server.Close()
	p, err := New("youcom", web.Options{BaseURL: server.URL + "/mcp/free"})
	if err != nil {
		t.Fatal(err)
	}
	if result, err := p.Search(t.Context(), web.SearchRequest{Query: "fixture query"}); err != nil || len(result.Sources) != 3 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}

func TestYoucomKeyedSearchSendsKeyToREST(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkYoucomRESTRequest(t, r, "fixture-secret", 10)
		io.WriteString(w, youcomResults)
	}))
	defer server.Close()
	p, err := New("youcom", web.Options{BaseURL: server.URL + "/v1/search", APIKey: "fixture-secret"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := p.Search(t.Context(), web.SearchRequest{Query: "fixture query"})
	if err != nil || len(result.Sources) != 3 || result.Sources[0].Summary == nil || *result.Sources[0].Summary != "Relevant source text" {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}

func TestYoucomSearchLimitsErrorsAndEmptyResults(t *testing.T) {
	for _, keyed := range []bool{false, true} {
		for _, tc := range []struct {
			status      int
			reply, code string
			empty       bool
		}{
			{200, `{"results":{"web":[]}}`, "", true},
			{200, `{"results":{}}`, "", true},
			{200, `{}`, "WEB_PROVIDER_FAILED", false}, {200, `{"results":`, "WEB_PROVIDER_FAILED", false},
			{400, `{"error":"invalid request parameter(s)"}`, "WEB_PROVIDER_FAILED", false},
			{401, `{"detail":"fixture-secret"}`, "WEB_PROVIDER_AUTH", false}, {403, `{}`, "WEB_PROVIDER_AUTH", false},
			{402, `{}`, "WEB_PROVIDER_QUOTA", false},
			{429, `{}`, "WEB_PROVIDER_RATE_LIMIT", false},
			{500, `{}`, "WEB_PROVIDER_FAILED", false},
		} {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if keyed {
					checkYoucomRESTRequest(t, r, "fixture-secret", 50)
				} else {
					checkYoucomMCPRequest(t, r, 50)
				}
				w.WriteHeader(tc.status)
				if !keyed && tc.status == 200 {
					io.WriteString(w, youcomRPC(tc.reply))
					return
				}
				io.WriteString(w, tc.reply)
			}))
			path := "/mcp/free"
			if keyed {
				path = "/v1/search"
			}
			options := web.Options{BaseURL: server.URL + path}
			if keyed {
				options.APIKey = "fixture-secret"
			}
			p, err := New("youcom", options)
			if err != nil {
				server.Close()
				t.Fatal(err)
			}
			result, err := p.Search(t.Context(), web.SearchRequest{Query: "fixture query", MaxResults: 100})
			server.Close()
			if tc.code == "" {
				if err != nil || len(result.Sources) != 0 {
					t.Fatalf("keyed=%v empty response=%+v err=%v", keyed, result, err)
				}
				continue
			}
			failure, ok := err.(*web.Error)
			if !ok || failure.Code != tc.code || strings.Contains(err.Error(), "fixture-secret") {
				t.Fatalf("keyed=%v HTTP %d: error=%v", keyed, tc.status, err)
			}
		}
	}
}

func TestYoucomMCPToolAndProtocolErrors(t *testing.T) {
	for _, reply := range []string{
		`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"Error: Query is required"}],"isError":true}}`,
		`{"jsonrpc":"2.0","id":1,"error":{"code":-32601,"message":"Tool not found"}}`,
		`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"not json"}]}}`,
		`{"jsonrpc":"2.0","id":1,"result":{"content":[]}}`,
		`{"jsonrpc":"2.0","id":1}`,
		`not json`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, reply) }))
		p, _ := New("youcom", web.Options{BaseURL: server.URL})
		_, err := p.Search(t.Context(), web.SearchRequest{Query: "fixture query"})
		server.Close()
		if !isWebError(err, "WEB_PROVIDER_FAILED") {
			t.Errorf("reply %s: error=%v", reply, err)
		}
	}
}

func TestYoucomSearchValidationCancellationRedirectAndSizeLimit(t *testing.T) {
	for _, key := range []string{" bad", "bad\nkey", strings.Repeat("x", 4097)} {
		if _, err := New("youcom", web.Options{APIKey: key}); err == nil {
			t.Fatal("invalid key accepted")
		}
	}
	if _, err := New("youcom", web.Options{}); err != nil {
		t.Fatalf("empty key must select the keyless MCP server: %v", err)
	}
	var calls atomic.Int32
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer empty.Close()
	p, _ := New("youcom", web.Options{BaseURL: empty.URL})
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
	p, _ = New("youcom", web.Options{BaseURL: redirect.URL, APIKey: "fixture-secret"})
	if _, err := p.Search(t.Context(), web.SearchRequest{Query: "fixture"}); err == nil || followed.Load() != 0 {
		t.Fatal("credential redirect was followed")
	}

	for _, keyed := range []bool{false, true} {
		for _, size := range []int{4 << 20, (4 << 20) + 1} {
			prefix, suffix := `{"results":{"web":[{"url":"https://example.com/large","description":"`, `"}]}}`
			if !keyed {
				prefix, suffix = `{"jsonrpc":"2.0","id":1,"result":{"content":[],"structuredContent":`+prefix, suffix+`,"isError":false}}`
			}
			reply := prefix + strings.Repeat("x", size-len(prefix)-len(suffix)) + suffix
			large := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, reply) }))
			options := web.Options{BaseURL: large.URL}
			if keyed {
				options.APIKey = "fixture-secret"
			}
			p, _ = New("youcom", options)
			result, err := p.Search(t.Context(), web.SearchRequest{Query: "fixture"})
			large.Close()
			if size > 4<<20 {
				if !isWebError(err, "WEB_PROVIDER_FAILED") {
					t.Fatalf("keyed=%v oversized response accepted: %v", keyed, err)
				}
			} else if err != nil || len(result.Sources) != 1 {
				t.Fatalf("keyed=%v response at the size limit rejected: %v (len %d)", keyed, err, len(reply))
			}
		}
	}

	started := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		close(started)
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	}))
	defer slow.Close()
	p, _ = New("youcom", web.Options{BaseURL: slow.URL})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := p.Search(ctx, web.SearchRequest{Query: "fixture"}); done <- err }()
	<-started
	cancel()
	select {
	case err := <-done:
		if failure, ok := err.(*web.Error); !ok || failure.Code != "WEB_ABORTED" {
			t.Fatalf("cancellation=%v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("request did not cancel")
	}
}

func TestYoucomIsRegisteredAndKeyOptional(t *testing.T) {
	factory, ok := Lookup("youcom")
	if !ok || factory == nil {
		t.Fatal("youcom is not registered")
	}
	found := false
	for _, descriptor := range Catalog() {
		switch descriptor.ID {
		case "youcom":
			found = descriptor.Name == "You.com" && descriptor.KeyOptional
		case "keenable":
			if !descriptor.KeyOptional {
				t.Error("keenable lost keyOptional")
			}
		default:
			if descriptor.KeyOptional {
				t.Errorf("%s unexpectedly key-optional", descriptor.ID)
			}
		}
		if want := descriptor.ID == "keenable" || descriptor.ID == "youcom"; KeyOptional(descriptor.ID) != want {
			t.Errorf("%s: KeyOptional=%v, want %v", descriptor.ID, KeyOptional(descriptor.ID), want)
		}
	}
	if !found || Default == "youcom" {
		t.Fatal("youcom missing from the catalog or became the default")
	}
	p, err := New("youcom", web.Options{})
	if err != nil || p.Name() != "youcom" {
		t.Fatalf("registry could not build keyless youcom: %v", err)
	}
}
