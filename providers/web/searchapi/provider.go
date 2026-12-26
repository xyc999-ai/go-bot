package searchapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go-bot/internal/providersettings"
	"go-bot/providers/web/internal/standard"
	"go-bot/thirdparty/providerhttp"
	api "go-bot/thirdparty/searchapi"
	"go-bot/web"
)

const ID = "searchapi"
const name = "SearchApi"

type Provider struct {
	endpoint, key string
	http          *http.Client
}

func New(options web.Options) (web.SearchProvider, error) {
	if options.APIKey == "" || !providersettings.ValidAPIKey(options.APIKey) || strings.IndexFunc(options.APIKey, notHeaderSafe) != -1 {
		return nil, errors.New("invalid SearchApi API key")
	}
	endpoint := options.BaseURL
	if endpoint == "" {
		endpoint = api.Endpoint
	}
	return &Provider{endpoint, options.APIKey, providerhttp.New(30 * time.Second)}, nil
}

// notHeaderSafe matches everything outside visible ASCII, such as a space or
// an ellipsis pasted with the key.
func notHeaderSafe(r rune) bool { return r <= ' ' || r > '~' }

func (*Provider) Name() string { return ID }

func (p *Provider) Search(ctx context.Context, request web.SearchRequest) (web.SearchResult, error) {
	query := web.CollapseSpace(request.Query)
	if query == "" {
		return web.SearchResult{}, &web.Error{Code: "WEB_INVALID_QUERY", Message: "SearchApi requires a non-empty search query."}
	}
	response, status, err := api.Search(ctx, p.http, p.endpoint, p.key, query)
	if err := standard.Failed(name, status, err); err != nil {
		return web.SearchResult{}, err
	}
	// A failed search can also arrive with HTTP 200.
	if response.Metadata != nil && response.Metadata.Status != "" && response.Metadata.Status != "Success" ||
		response.Error != "" && response.Error != api.NoResults {
		return web.SearchResult{}, &web.Error{Code: "WEB_PROVIDER_FAILED", Message: "SearchApi could not complete the search."}
	}
	if len(response.Results) == 0 {
		if response.Metadata == nil && response.Error == "" {
			return web.SearchResult{}, standard.Invalid(name)
		}
		return web.SearchResult{Sources: []web.SearchSource{}}, nil
	}
	count := standard.Count(request)
	result := web.SearchResult{Sources: make([]web.SearchSource, 0, min(count, len(response.Results)))}
	for _, row := range response.Results {
		if source, ok := standard.Source(row.Link, title(row), row.Snippet, "", published(row.Date)); ok {
			result.Sources = append(result.Sources, source)
			if len(result.Sources) == count {
				break
			}
		}
	}
	if len(result.Sources) == 0 {
		return web.SearchResult{}, standard.Invalid(name)
	}
	return result, nil
}

// title names the publisher when the link is a Google redirect, which hides it.
func title(row api.Result) string {
	title, domain := strings.TrimSpace(row.Title), strings.TrimSpace(row.Domain)
	if title == "" || domain == "" || !googleRedirect(row.Link) {
		return title
	}
	return title + " (" + domain + ")"
}

func googleRedirect(link string) bool {
	parsed, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return (host == "google.com" || host == "www.google.com") && parsed.Path == "/goto"
}

// published keeps calendar dates only: an age such as "2 days ago" is not a
// publication date.
func published(date string) string {
	parsed, err := time.Parse("Jan 2, 2006", strings.TrimSpace(date))
	if err != nil {
		return ""
	}
	return parsed.Format(time.DateOnly)
}
