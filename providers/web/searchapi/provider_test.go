package searchapi

import (
	"testing"

	api "go-bot/thirdparty/searchapi"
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
	if api.Endpoint != "https://www.searchapi.io/api/v1/search" {
		t.Fatal("SearchApi endpoint changed")
	}
}

func TestTitleNamesTheSiteBehindAGoogleRedirect(t *testing.T) {
	const redirect = "https://www.google.com/goto?url=CAES"
	for _, tc := range []struct {
		row  api.Result
		want string
	}{
		{api.Result{Link: redirect, Title: "Report", Domain: "example.com"}, "Report (example.com)"},
		{api.Result{Link: "https://google.com/goto?url=CAES", Title: "Report", Domain: "example.com"}, "Report (example.com)"},
		{api.Result{Link: redirect, Title: "Report"}, "Report"},
		{api.Result{Link: redirect, Domain: "example.com"}, ""},
		{api.Result{Link: "https://example.com/report", Title: "Report", Domain: "example.com"}, "Report"},
		{api.Result{Link: "https://example.com/goto?url=CAES", Title: "Report", Domain: "example.com"}, "Report"},
		{api.Result{Link: "https://www.google.com/about", Title: "Report", Domain: "www.google.com"}, "Report"},
	} {
		if got := title(tc.row); got != tc.want {
			t.Errorf("title(%+v) = %q, want %q", tc.row, got, tc.want)
		}
	}
}

func TestPublishedKeepsCalendarDatesOnly(t *testing.T) {
	for date, want := range map[string]string{
		"Nov 1, 2026": "2026-11-01", " Jun 23, 2026 ": "2026-06-23",
		"2 days ago": "", "6 years ago": "", "": "",
	} {
		if got := published(date); got != want {
			t.Errorf("published(%q) = %q, want %q", date, got, want)
		}
	}
}
