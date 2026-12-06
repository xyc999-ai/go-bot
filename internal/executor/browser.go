package executor

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const browserRoot = "/tmp/agent-browser"

// Keep the socket path short enough for the CLI's named Unix sockets. The
// owner file lets the plugin discover the full Session identity independently.
func browserEnvironment(sessionID string) ([]string, error) {
	digest := sha256.Sum256([]byte(sessionID))
	directory := filepath.Join(browserRoot, hex.EncodeToString(digest[:8]))
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	owner := filepath.Join(directory, "owner.json")
	data, _ := json.Marshal(struct {
		SessionID string `json:"agentSessionId"`
	}{sessionID})
	file, err := os.OpenFile(owner, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err == nil {
		_, err = file.Write(data)
		err = errors.Join(err, file.Close())
	} else if os.IsExist(err) {
		existing, readErr := os.ReadFile(owner)
		if readErr != nil {
			return nil, readErr
		}
		if string(existing) != string(data) {
			return nil, fmt.Errorf("browser directory owner mismatch")
		}
		err = nil
	}
	if err != nil {
		return nil, err
	}
	return []string{"AGENT_BROWSER_SOCKET_DIR=" + directory, "AGENT_BROWSER_CONTENT_BOUNDARIES=1", "AGENT_BROWSER_MAX_OUTPUT=20000"}, nil
}
