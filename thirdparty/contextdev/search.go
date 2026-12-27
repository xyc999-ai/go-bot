// Package contextdev contains the wire contract for Context.dev web search.
package contextdev

import (
	"context"
	"net/http"

	"go-bot/thirdparty/providerhttp"
)

const Endpoint = "https://api.context.dev/v1/search"

type Result struct {
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Highlights  []string `json:"highlights"`
	PublishedAt string   `json:"published_at"`
}

type Response struct {
	Results []Result `json:"results"`
}

func Search(ctx context.Context, client *http.Client, endpoint, key, query string, count int) (Response, int, error) {
	input := struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
		Index struct {
			ID         string `json:"id"`
			Highlights struct {
				MaxCharacters int `json:"maxCharacters"`
			} `json:"highlights"`
		} `json:"index"`
	}{Query: query, Limit: count}
	input.Index.ID = "web"
	input.Index.Highlights.MaxCharacters = 800
	var output Response
	status, err := providerhttp.Post(ctx, client, endpoint, "Authorization", "Bearer "+key, input, &output, 4<<20)
	return output, status, err
}
