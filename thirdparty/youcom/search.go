// Package youcom contains the wire contract for You.com Search.
package youcom

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"go-bot/thirdparty/providerhttp"
)

// Endpoint is the keyed Search API. MCPEndpoint is the keyless MCP server,
// whose you-search tool returns the same results.
const (
	Endpoint    = "https://ydc-index.io/v1/search"
	MCPEndpoint = "https://api.you.com/mcp/free"
)

type Result struct {
	Title       string   `json:"title"`
	URL         string   `json:"url"`
	Description string   `json:"description"`
	Snippets    []string `json:"snippets"`
	PageAge     string   `json:"page_age"`
}

type Response struct {
	Results *struct {
		Web []Result `json:"web"`
	} `json:"results"`
}

type rpcReply struct {
	Result *struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Structured json.RawMessage `json:"structuredContent"`
		IsError    bool            `json:"isError"`
	} `json:"result"`
	Error json.RawMessage `json:"error"`
}

// Search calls the keyed API with X-API-Key when key is set. With an empty
// key it calls the keyless MCP tool instead.
func Search(ctx context.Context, client *http.Client, endpoint, key, query string, count int) (Response, int, error) {
	if key != "" {
		input := struct {
			Query string `json:"query"`
			Count int    `json:"count"`
		}{Query: query, Count: count}
		var output Response
		status, err := providerhttp.PostHeaders(ctx, client, endpoint, map[string]string{"X-API-Key": key}, input, &output, 4<<20)
		return output, status, err
	}
	return mcpSearch(ctx, client, endpoint, query, count)
}

func mcpSearch(ctx context.Context, client *http.Client, endpoint, query string, count int) (Response, int, error) {
	input := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "you-search",
			"arguments": map[string]any{"query": query, "count": count},
		},
	}
	body, err := json.Marshal(input)
	if err != nil {
		return Response{}, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return Response{}, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	// The MCP server requires clients to accept both reply formats.
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := client.Do(req)
	if err != nil {
		return Response{}, 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Response{}, res.StatusCode, nil
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, (4<<20)+1))
	if err != nil {
		return Response{}, res.StatusCode, err
	}
	if len(raw) > 4<<20 || len(raw) == 0 {
		return Response{}, res.StatusCode, providerhttp.ErrResponse
	}
	if strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		raw = sseData(raw)
	}
	var reply rpcReply
	if json.Unmarshal(raw, &reply) != nil || len(reply.Error) > 0 || reply.Result == nil || reply.Result.IsError {
		return Response{}, res.StatusCode, providerhttp.ErrResponse
	}
	payload := reply.Result.Structured
	if len(payload) == 0 || string(payload) == "null" {
		payload = nil
		for _, item := range reply.Result.Content {
			if item.Type == "text" {
				payload = []byte(item.Text)
				break
			}
		}
	}
	var output Response
	if len(payload) == 0 || json.Unmarshal(payload, &output) != nil {
		return Response{}, res.StatusCode, providerhttp.ErrResponse
	}
	return output, res.StatusCode, nil
}

// sseData joins the data lines of the first event that carries a JSON-RPC reply.
func sseData(raw []byte) []byte {
	var data []string
	flush := func() []byte {
		if len(data) == 0 {
			return nil
		}
		joined := strings.Join(data, "\n")
		data = nil
		if strings.Contains(joined, "\"jsonrpc\"") {
			return []byte(joined)
		}
		return nil
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		switch {
		case line == "":
			if event := flush(); event != nil {
				return event
			}
		case strings.HasPrefix(line, "data:"):
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if event := flush(); event != nil {
		return event
	}
	return nil
}
