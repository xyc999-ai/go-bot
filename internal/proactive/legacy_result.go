// Package proactive owns Host-side wake scheduling and background progress.
// It reuses the ordinary Agent loop and conversation history.
package proactive

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

type LegacyCheck struct {
	At     string `json:"at"`
	Reason string `json:"reason"`
}

type LegacyEvidence struct {
	Title     string `json:"title"`
	Reference string `json:"reference"`
}

type LegacyNotification struct {
	Message  string           `json:"message"`
	Evidence []LegacyEvidence `json:"evidence"`
}

// LegacyResult is only the old journal format, never the current Agent output contract.
type LegacyResult struct {
	WorkSummary string              `json:"workSummary"`
	NextCheck   LegacyCheck         `json:"nextCheck"`
	Notify      *LegacyNotification `json:"notify"`
}

// DecodeLegacyResult reads the pre-upgrade structured-output format for recovery.
// A zero time accepts previously valid decisions whose scheduled time has passed.
func DecodeLegacyResult(raw json.RawMessage, now time.Time) (LegacyResult, error) {
	var result LegacyResult
	if len(raw) > 48<<10 {
		return result, errors.New("proactive result exceeds 48 KiB")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return result, errors.New("proactive result must be an object")
	}
	for _, name := range []string{"workSummary", "nextCheck", "notify"} {
		if _, ok := fields[name]; !ok {
			return result, fmt.Errorf("proactive result requires %s", name)
		}
	}
	if bytes.Equal(bytes.TrimSpace(fields["nextCheck"]), []byte("null")) {
		return result, errors.New("nextCheck must contain a future at and a reason; null is not allowed")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil {
		return result, err
	}
	if !errors.Is(decoder.Decode(new(any)), io.EOF) {
		return result, errors.New("proactive result must contain exactly one object")
	}
	if strings.TrimSpace(result.WorkSummary) == "" || len([]rune(result.WorkSummary)) > 4000 {
		return result, errors.New("workSummary must contain 1–4000 characters")
	}
	if strings.TrimSpace(result.NextCheck.Reason) == "" || len([]rune(result.NextCheck.Reason)) > 1000 {
		return result, errors.New("nextCheck.reason must contain 1–1000 characters")
	}
	at, err := time.Parse(time.RFC3339Nano, result.NextCheck.At)
	if err != nil {
		return result, errors.New("nextCheck.at must be an absolute RFC 3339 time with a timezone")
	}
	if !now.IsZero() && at.UnixMilli() <= now.UnixMilli() {
		return result, errors.New("nextCheck.at must be in the future; sample the current time and choose again")
	}
	if result.Notify != nil {
		if strings.TrimSpace(result.Notify.Message) == "" || len([]rune(result.Notify.Message)) > 8000 || result.Notify.Evidence == nil || len(result.Notify.Evidence) > 20 {
			return result, errors.New("notify requires a message of 1–8000 characters and an evidence array of at most 20 items")
		}
		for _, item := range result.Notify.Evidence {
			if strings.TrimSpace(item.Title) == "" || strings.TrimSpace(item.Reference) == "" || len(item.Title) > 500 || len(item.Reference) > 2000 {
				return result, errors.New("evidence requires a title and reference")
			}
		}
	}
	return result, nil
}

func (c LegacyCheck) UnixMilli() int64 {
	at, _ := time.Parse(time.RFC3339Nano, c.At)
	return at.UnixMilli()
}
