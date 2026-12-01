package main

import (
	"context"
	"errors"
	"os"
	"slices"
)

type agentModel struct {
	ID, Name  string
	IsDefault bool
	// Efforts are the reasoning levels the provider reports for this model,
	// in its order; DefaultEffort is the one it uses when none is sent.
	Efforts       []string
	DefaultEffort string
}

type agentProviderStatus struct {
	Status       string
	Models       []agentModel
	Ready        bool
	CatalogError bool
}

func (b *codexBridge) models(ctx context.Context) agentProviderStatus {
	defer os.RemoveAll(b.work)
	r, closeRPC, err := b.openRPC(ctx)
	if err != nil {
		return agentProviderStatus{Status: "Codex status unavailable"}
	}
	defer closeRPC()
	signedIn, err := r.chatGPTAccount()
	if err != nil {
		return agentProviderStatus{Status: "Codex status unavailable"}
	}
	if !signedIn {
		return agentProviderStatus{Status: "Not signed in"}
	}
	result := agentProviderStatus{Status: "Signed in with ChatGPT", Ready: true}
	result.Models, err = readCodexModels(r)
	result.CatalogError = err != nil
	return result
}

func readCodexModels(r *codexRPC) ([]agentModel, error) {
	var models []agentModel
	seen := map[string]bool{}
	cursor := ""
	for range 10 {
		params := map[string]any{"limit": 50, "includeHidden": false}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var page struct {
			Data []struct {
				ID, Model, DisplayName    string
				IsDefault, Hidden         bool
				InputModalities           []string
				SupportedReasoningEfforts []struct {
					ReasoningEffort string
				}
				DefaultReasoningEffort string
			}
			NextCursor string
		}
		if err := r.call("model/list", params, &page); err != nil {
			return nil, err
		}
		for _, m := range page.Data {
			id := pick(m.Model != "", m.Model, m.ID)
			if id != "" && !m.Hidden && !seen[id] &&
				(len(m.InputModalities) == 0 || slices.Contains(m.InputModalities, "text")) {
				seen[id] = true
				model := agentModel{ID: id, Name: pick(m.DisplayName != "", m.DisplayName, id), IsDefault: m.IsDefault}
				for _, e := range m.SupportedReasoningEfforts {
					if agentEffortName.MatchString(e.ReasoningEffort) && !slices.Contains(model.Efforts, e.ReasoningEffort) {
						model.Efforts = append(model.Efforts, e.ReasoningEffort)
					}
				}
				if slices.Contains(model.Efforts, m.DefaultReasoningEffort) {
					model.DefaultEffort = m.DefaultReasoningEffort
				}
				models = append(models, model)
			}
		}
		if page.NextCursor == "" {
			return models, nil
		}
		if page.NextCursor == cursor {
			break
		}
		cursor = page.NextCursor
	}
	return nil, errors.New("The Codex model list was incomplete")
}
