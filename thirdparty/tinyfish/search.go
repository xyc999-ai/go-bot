// Package tinyfish contains the wire contract for TinySearch, TinyFish's web search API.
package tinyfish

import (
	"context"
	"net/http"
	"net/url"

	"go-bot/thirdparty/providerhttp"
)

const Endpoint = "https://api.search.tinyfish.ai/"

// MaxResults is one page; the API takes no result count.
const MaxResults = 10

// MaxQueryRunes is the longest query the API accepts.
const MaxQueryRunes = 2000

// ClientName tells TinyFish which integration sent the request.
const ClientName = "go-bot"

type Result struct {
	URL     string `json:"url"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
	Date    string `json:"date"`
}

type Response struct {
	Results []Result `json:"results"`
}

func Search(ctx context.Context, client *http.Client, endpoint, key, query string) (Response, int, error) {
	headers := map[string]string{"X-API-Key": key, "X-TF-Client-Name": ClientName}
	var output Response
	status, err := providerhttp.Get(ctx, client, endpoint, url.Values{"query": {query}}, headers, &output, 4<<20)
	return output, status, err
}
