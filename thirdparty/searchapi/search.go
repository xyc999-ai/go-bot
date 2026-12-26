// Package searchapi contains the wire contract for SearchApi's Google Search API.
package searchapi

import (
	"context"
	"net/http"
	"net/url"

	"go-bot/thirdparty/providerhttp"
)

const Endpoint = "https://www.searchapi.io/api/v1/search"

// NoResults is the error text the API sends, with HTTP 200, for a search that
// completed without matches.
const NoResults = "Google didn't return any results."

type Result struct {
	Link    string `json:"link"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
	// Domain is the publisher's host. It can be absent.
	Domain string `json:"domain"`
	// Date is a calendar date such as "Nov 11, 2026" or an age such as "2 days ago".
	Date string `json:"date"`
}

type Metadata struct {
	Status string `json:"status"`
}

type Response struct {
	Metadata *Metadata `json:"search_metadata"`
	Error    string    `json:"error"`
	Results  []Result  `json:"organic_results"`
}

// Search asks for the first Google results page. The page size is not
// configurable, so callers trim the results themselves.
func Search(ctx context.Context, client *http.Client, endpoint, key, query string) (Response, int, error) {
	input := url.Values{"engine": {"google"}, "q": {query}}
	var output Response
	status, err := providerhttp.Get(ctx, client, endpoint, input, map[string]string{"Authorization": "Bearer " + key}, &output, 4<<20)
	return output, status, err
}
