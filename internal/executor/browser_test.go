package executor

import (
	"encoding/json"
	"github.com/google/uuid"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrowserDirectoriesAreStableAndIsolatedByAgent(t *testing.T) {
	a, b := uuid.NewString(), uuid.NewString()
	first, err := browserEnvironment(a)
	if err != nil {
		t.Fatal(err)
	}
	second, err := browserEnvironment(b)
	if err != nil {
		t.Fatal(err)
	}
	root := func(env []string) string { return strings.TrimPrefix(env[0], "AGENT_BROWSER_SOCKET_DIR=") }
	t.Cleanup(func() { _ = os.RemoveAll(root(first)); _ = os.RemoveAll(root(second)) })
	again, err := browserEnvironment(a)
	if err != nil || root(first) != root(again) || root(first) == root(second) {
		t.Fatal(first, second, again, err)
	}
	// Upstream allows 64-character names; Linux sockaddr_un must fit the result.
	if len(filepath.Join(root(first), strings.Repeat("a", 64)+".sock")) >= 108 {
		t.Fatal("socket directory is too long")
	}
	raw, err := os.ReadFile(filepath.Join(root(first), "owner.json"))
	if err != nil {
		t.Fatal(err)
	}
	var owner struct {
		ID string `json:"agentSessionId"`
	}
	if json.Unmarshal(raw, &owner) != nil || owner.ID != a {
		t.Fatal(string(raw))
	}
}
