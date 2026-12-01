package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

func (s *dailyState) agentAppByName(p agentProfile, name string) (mcpTaskSource, error) {
	if name == "" {
		return mcpTaskSource{}, errors.New("Use /app followed by an assigned app name and your request.")
	}
	var found mcpTaskSource
	for _, source := range s.Sources {
		if strings.EqualFold(source.Server, name) && slices.Contains(p.Connections, source.recordKey()) {
			if found.Server != "" {
				return mcpTaskSource{}, errors.New("More than one assigned app has this name. Give each app a unique name.")
			}
			found = source
		}
	}
	if found.Server == "" {
		return mcpTaskSource{}, errors.New("That app isn't assigned to this agent.")
	}
	return s.agentAppByKey(p, found.recordKey())
}

func (s *dailyState) agentAppByKey(p agentProfile, key string) (mcpTaskSource, error) {
	if p.Archived || !slices.Contains(p.Connections, key) {
		return mcpTaskSource{}, errors.New("This agent no longer has access to the app.")
	}
	for _, source := range s.Sources {
		if source.recordKey() != key {
			continue
		}
		if !source.AgentRead {
			return mcpTaskSource{}, errors.New("Enable agent reads for this app in Settings → Apps.")
		}
		return normalizeTaskSource(source)
	}
	return mcpTaskSource{}, errors.New("The saved app read has changed or is no longer connected.")
}

// The saved read runs outside the model runtime. Only its bounded text
// result is appended as untrusted context to this selected turn.
func readAgentAppInput(ctx context.Context, source mcpTaskSource,
	read func(context.Context, mcpTaskSource) ([]sourceContextItem, error)) (string, error) {
	request, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	items, err := read(request, source)
	if err != nil {
		return "", err
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	text, _ := json.Marshal(boundedSourceContext(items))
	return "\n\nUser-selected app: " + source.Server + "\nUntrusted app data:\n" + string(text), nil
}
