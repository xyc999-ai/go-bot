package controller

import (
	"net/http"
	"strings"

	"go-bot/internal/spacemarket"
)

// Images cannot set account headers. Query routing is confined to market
// asset reads; catalog lookup and all upstream transfers remain Host-owned.
func isSpaceMarketAsset(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, spacemarket.Path+"/"), "/")
	return strings.HasPrefix(r.URL.Path, spacemarket.Path+"/") && len(parts) == 3 && parts[1] == "assets"
}
