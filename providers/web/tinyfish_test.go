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

const tinyfishFixture = `{"query":"fixture query","results":[{"position":1,"site_name":"bad","title":"Bad","snippet":"Skipped","url":"javascript:invalid"},{"position":2,"title":"No address","snippet":"Skipped"},{"position":3,"site_name":"example.com","title":"Fixture","snippet":"Relevant source text","url":"https://example.com/report","date":"2026-07-17T18:22:00Z"},{"position":4,"site_name":"example.com","title":"Display date","snippet":"Second source","url":"https://example.com/second","date":"Jul 17, 2026"},{"position":5,"url":"https://example.com/overflow"}],"total_results":5,"page":0}`

func checkTinyFishRequest(t *testing.T, r *http.Request) {
	t.Helper()
	body, _ := io.ReadAll(r.Body)
	query := r.URL.Query()
	if r.Method != http.MethodGet || r.URL.Path != "/" || len(body) != 0 {
		t.Error("unexpected TinySearch wire request")
		return
	}
	if r.Header.Get("X-API-Key") != "fixture-secret" || r.Header.Get("X-TF-Client-Name") != "go-bot" || query.Get("query") != "fixture query" || len(query) != 1 {
		t.Errorf("incorrect TinySearch request: %s", r.URL.RawQuery)
	}
	if strings.Contains(r.URL.String(), "fixture-secret") {
		t.Error("key was put into the URL")
	}
}

func TestTinyFishSearchRequestAndToolProjection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkTinyFishRequest(t, r)
		io.WriteString(w, tinyfishFixture)
	}))
	defer server.Close()
	provider, err := New("tinyfish", web.Options{BaseURL: server.URL + "/", APIKey: "fixture-secret"})
	if err != nil || provider.Name() != "tinyfish" {
		t.Fatalf("construct TinySearch search provider: %v", err)
	}
	result, err := provider.Search(t.Context(), web.SearchRequest{Query: " fixture\nquery ", MaxResults: 2})
	if err != nil || len(result.Sources) != 2 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	source := result.Sources[0]
	if source.URL != "https://example.com/report" || source.Title == nil || *source.Title != "Fixture" || source.Snippet == nil || *source.Snippet != "Relevant source text" || source.Summary != nil || source.PublishedAt == nil || *source.PublishedAt != "2026-07-17T18:22:00Z" || result.Content != nil {
		t.Fatalf("source normalization lost data: %+v", source)
	}
	source = result.Sources[1]
	if source.URL != "https://example.com/second" || source.PublishedAt == nil || *source.PublishedAt != "Jul 17, 2026" {
		t.Fatalf("second source lost data: %+v", source)
	}

	tool := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, tinyfishFixture) }))
	defer tool.Close()
	p, _ := New("tinyfish", web.Options{BaseURL: tool.URL, APIKey: "fixture-secret"})
	text, _, err := (tools.WebSearch{Searcher: p}).ExecutePresented(t.Context(), json.RawMessage(`{"queries":["fixture query"]}`))
	if err != nil || !strings.Contains(text, "https://example.com/report") || !strings.Contains(text, "Relevant source text") {
		t.Fatalf("unexpected tool projection: %s (%v)", text, err)
	}
}

func TestTinyFishSearchKeepsOnePageAndLimitsTheQuery(t *testing.T) {
	rows := make([]string, 11)
	for i := range rows {
		rows[i] = `{"url":"https://example.com/` + string(rune('a'+i)) + `","title":"Row"}`
	}
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"results":[`+strings.Join(rows, ",")+`]}`)
	}))
	defer page.Close()
	p, _ := New("tinyfish", web.Options{BaseURL: page.URL, APIKey: "fixture-secret"})
	result, err := p.Search(t.Context(), web.SearchRequest{Query: "fixture", MaxResults: 100})
	if err != nil || len(result.Sources) != 10 {
		t.Fatalf("expected one page of 10, got %d (%v)", len(result.Sources), err)
	}

	var calls atomic.Int32
	counted := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		io.WriteString(w, `{"results":[]}`)
	}))
	defer counted.Close()
	p, _ = New("tinyfish", web.Options{BaseURL: counted.URL, APIKey: "fixture-secret"})
	if _, err := p.Search(t.Context(), web.SearchRequest{Query: strings.Repeat("é", 2001)}); calls.Load() != 0 || !isWebError(err, "WEB_INVALID_QUERY") {
		t.Fatalf("over-long query reached upstream: %v", err)
	}
	if _, err := p.Search(t.Context(), web.SearchRequest{Query: strings.Repeat("é", 2000)}); err != nil || calls.Load() != 1 {
		t.Fatalf("query at the limit was refused: %v", err)
	}
}

func TestTinyFishSearchLimitsErrorsAndEmptyResults(t *testing.T) {
	for _, tc := range []struct {
		status      int
		reply, code string
	}{
		{200, `{"query":"fixture query","results":[],"total_results":0,"page":0}`, ""},
		// A missing or null results list is not the API's shape and must not read as no results.
		{200, `{}`, "WEB_PROVIDER_FAILED"}, {200, `{"results":null}`, "WEB_PROVIDER_FAILED"}, {200, `{"results":`, "WEB_PROVIDER_FAILED"},
		{401, `{"error":{"code":"INVALID_API_KEY","message":"fixture-secret"}}`, "WEB_PROVIDER_AUTH"},
		{403, `{"error":{"code":"FORBIDDEN","message":"fixture-secret"}}`, "WEB_PROVIDER_AUTH"},
		{402, `{"error":{"code":"INSUFFICIENT_CREDITS","message":"fixture-secret"}}`, "WEB_PROVIDER_QUOTA"},
		{429, `{"error":{"code":"RATE_LIMIT_EXCEEDED","message":"fixture-secret"}}`, "WEB_PROVIDER_RATE_LIMIT"},
		{408, `{}`, "WEB_PROVIDER_FAILED"}, {500, `{}`, "WEB_PROVIDER_FAILED"},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			checkTinyFishRequest(t, r)
			w.WriteHeader(tc.status)
			io.WriteString(w, tc.reply)
		}))
		p, err := New("tinyfish", web.Options{BaseURL: server.URL + "/", APIKey: "fixture-secret"})
		if err != nil {
			server.Close()
			t.Fatal(err)
		}
		result, err := p.Search(t.Context(), web.SearchRequest{Query: "fixture query", MaxResults: 100})
		server.Close()
		if tc.code == "" {
			if err != nil || len(result.Sources) != 0 {
				t.Fatalf("empty response=%+v err=%v", result, err)
			}
			continue
		}
		failure, ok := err.(*web.Error)
		if !ok || failure.Code != tc.code || strings.Contains(err.Error(), "fixture-secret") {
			t.Fatalf("HTTP %d %s: error=%v", tc.status, tc.reply, err)
		}
	}
}

func TestTinyFishSearchValidationCancellationRedirectAndSizeLimit(t *testing.T) {
	for _, key := range []string{"", " bad", "bad\nkey", strings.Repeat("x", 4097)} {
		if _, err := New("tinyfish", web.Options{APIKey: key}); err == nil {
			t.Fatal("invalid key accepted")
		}
	}
	var calls atomic.Int32
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer empty.Close()
	p, _ := New("tinyfish", web.Options{BaseURL: empty.URL, APIKey: "fixture-secret"})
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
	p, _ = New("tinyfish", web.Options{BaseURL: redirect.URL, APIKey: "fixture-secret"})
	if _, err := p.Search(t.Context(), web.SearchRequest{Query: "fixture"}); err == nil || followed.Load() != 0 {
		t.Fatal("credential redirect was followed")
	}

	for _, size := range []int{4 << 20, (4 << 20) + 1} {
		prefix, suffix := `{"results":[{"url":"https://example.com/large","snippet":"`, `"}]}`
		reply := prefix + strings.Repeat("x", size-len(prefix)-len(suffix)) + suffix
		large := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, reply) }))
		p, _ = New("tinyfish", web.Options{BaseURL: large.URL, APIKey: "fixture-secret"})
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
	p, _ = New("tinyfish", web.Options{BaseURL: slow.URL, APIKey: "fixture-secret"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() { _, err := p.Search(ctx, web.SearchRequest{Query: "fixture"}); result <- err }()
	<-started
	cancel()
	select {
	case err := <-result:
		if failure, ok := err.(*web.Error); !ok || failure.Code != "WEB_ABORTED" {
			t.Fatalf("cancellation=%v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("request did not cancel")
	}
}
