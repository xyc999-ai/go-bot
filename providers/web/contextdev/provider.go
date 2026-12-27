package contextdev

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"go-bot/internal/providersettings"
	"go-bot/providers/web/internal/standard"
	api "go-bot/thirdparty/contextdev"
	"go-bot/thirdparty/providerhttp"
	"go-bot/web"
)

const ID = "contextdev"
const name = "Context.dev"

type Provider struct {
	endpoint, key string
	http          *http.Client
}

func ValidAPIKey(key string) bool {
	return key != "" && providersettings.ValidAPIKey(key) && !strings.Contains(key, "${")
}

func New(options web.Options) (web.SearchProvider, error) {
	if !ValidAPIKey(options.APIKey) {
		return nil, errors.New("invalid Context.dev API key")
	}
	endpoint := options.BaseURL
	if endpoint == "" {
		endpoint = api.Endpoint
	}
	return &Provider{endpoint, options.APIKey, providerhttp.New(30 * time.Second)}, nil
}

func (*Provider) Name() string { return ID }

func (p *Provider) Search(ctx context.Context, request web.SearchRequest) (web.SearchResult, error) {
	query := web.CollapseSpace(request.Query)
	if query == "" || utf8.RuneCountInString(query) > 500 {
		return web.SearchResult{}, &web.Error{Code: "WEB_INVALID_QUERY", Message: "Context.dev requires a query of 1–500 characters."}
	}
	count := standard.Count(request)
	response, status, err := api.Search(ctx, p.http, p.endpoint, p.key, query, count)
	if errors.Is(err, context.Canceled) {
		err = context.Canceled
	} else if errors.Is(err, context.DeadlineExceeded) {
		err = context.DeadlineExceeded
	}
	if err := standard.Failed(name, status, err); err != nil {
		return web.SearchResult{}, err
	}
	if response.Results == nil {
		return web.SearchResult{}, standard.Invalid(name)
	}
	result := web.SearchResult{Sources: make([]web.SearchSource, 0, min(count, len(response.Results)))}
	for _, row := range response.Results {
		if source, ok := standard.Source(row.URL, row.Title, row.Description, strings.Join(row.Highlights, " "), row.PublishedAt); ok {
			result.Sources = append(result.Sources, source)
			if len(result.Sources) == count {
				break
			}
		}
	}
	return result, nil
}
