package youcom

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"go-bot/internal/providersettings"
	"go-bot/providers/web/internal/standard"
	"go-bot/thirdparty/providerhttp"
	api "go-bot/thirdparty/youcom"
	"go-bot/web"
)

const ID = "youcom"
const name = "You.com"

type Provider struct {
	endpoint, key string
	http          *http.Client
}

// New accepts an empty key: You.com then uses its keyless MCP server. A saved
// key moves the requests to the keyed Search API.
func New(options web.Options) (web.SearchProvider, error) {
	if !providersettings.ValidAPIKey(options.APIKey) {
		return nil, errors.New("invalid You.com API key")
	}
	endpoint := options.BaseURL
	if endpoint == "" {
		endpoint = api.MCPEndpoint
		if options.APIKey != "" {
			endpoint = api.Endpoint
		}
	}
	return &Provider{endpoint, options.APIKey, providerhttp.New(30 * time.Second)}, nil
}

func (*Provider) Name() string { return ID }

func (p *Provider) Search(ctx context.Context, request web.SearchRequest) (web.SearchResult, error) {
	query := web.CollapseSpace(request.Query)
	if query == "" {
		return web.SearchResult{}, &web.Error{Code: "WEB_INVALID_QUERY", Message: "You.com requires a non-empty search query."}
	}
	count := standard.Count(request)
	response, status, err := api.Search(ctx, p.http, p.endpoint, p.key, query, count)
	if err := standard.Failed(name, status, err); err != nil {
		return web.SearchResult{}, err
	}
	if response.Results == nil {
		return web.SearchResult{}, standard.Invalid(name)
	}
	result := web.SearchResult{Sources: make([]web.SearchSource, 0, min(count, len(response.Results.Web)))}
	for _, row := range response.Results.Web {
		summary := row.Description
		if strings.TrimSpace(summary) == "" && len(row.Snippets) > 0 {
			summary = row.Snippets[0]
		}
		if source, ok := standard.Source(row.URL, row.Title, "", summary, row.PageAge); ok {
			result.Sources = append(result.Sources, source)
			if len(result.Sources) == count {
				break
			}
		}
	}
	return result, nil
}
