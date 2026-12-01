package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

const claudeKeyEnv = "GROVE_ANTHROPIC_API_KEY"

var claudeClient = &http.Client{
	Timeout: 90 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type claudeAPI struct {
	base, key string
	client    *http.Client
}

func newClaudeAPI() (*claudeAPI, error) {
	key := strings.TrimSpace(os.Getenv(claudeKeyEnv))
	if key == "" {
		return nil, errors.New("Set " + claudeKeyEnv + " before starting Grove.")
	}
	return &claudeAPI{base: "https://api.anthropic.com", key: key, client: claudeClient}, nil
}

type claudeMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type claudeProvider struct {
	api      *claudeAPI
	history  []claudeMessage
	thread   string
	appInput func(context.Context) (string, error)
}

var (
	errClaudeAuth    = errors.New("Claude rejected the API key. Check " + claudeKeyEnv + ".")
	errClaudeRequest = errors.New("Claude could not complete the request.")
)

func (a *claudeAPI) request(ctx context.Context, method, path string, payload, result any) error {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return errClaudeRequest
		}
		body = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(ctx, method, a.base+path, body)
	if err != nil {
		return errClaudeRequest
	}
	request.Header.Set("x-api-key", a.key)
	request.Header.Set("anthropic-version", "2026-10-21")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := a.client.Do(request)
	if err != nil {
		return errClaudeRequest
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return errClaudeAuth
	case http.StatusTooManyRequests:
		return errors.New("Claude reached an API rate limit. Try again later.")
	case http.StatusNotFound:
		return errors.New("Claude could not find the specified model or API route.")
	case http.StatusBadRequest:
		// Name only a rejected reasoning level; other upstream text is not shown.
		body, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
		if text := strings.ToLower(string(body)); strings.Contains(text, "effort") || strings.Contains(text, "output_config") {
			return errors.New("Claude rejected the reasoning level. Choose another in Agent settings.")
		}
		return errClaudeRequest
	default:
		return errClaudeRequest
	}
	if json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(result) != nil {
		return errClaudeRequest
	}
	return nil
}

func (a *claudeAPI) listModels(ctx context.Context, firstOnly bool) ([]agentModel, error) {
	var models []agentModel
	seen := map[string]bool{}
	cursor := ""
	for range 10 {
		path := "/v1/models?limit=50"
		if cursor != "" {
			path += "&after_id=" + url.QueryEscape(cursor)
		}
		var page struct {
			Data []struct {
				ID           string
				DisplayName  string `json:"display_name"`
				Capabilities struct {
					Effort map[string]json.RawMessage
				}
			}
			HasMore bool   `json:"has_more"`
			LastID  string `json:"last_id"`
		}
		if err := a.request(ctx, http.MethodGet, path, nil, &page); err != nil {
			return nil, err
		}
		for _, model := range page.Data {
			if model.ID != "" && !seen[model.ID] {
				seen[model.ID] = true
				models = append(models, agentModel{ID: model.ID, Name: pick(model.DisplayName != "", model.DisplayName, model.ID),
					Efforts: claudeEfforts(model.Capabilities.Effort)})
			}
		}
		if !page.HasMore || firstOnly && len(models) != 0 {
			return models, nil
		}
		if page.LastID == "" || page.LastID == cursor {
			break
		}
		cursor = page.LastID
	}
	return nil, errors.New("The Claude model list was incomplete.")
}

func (a *claudeAPI) models(ctx context.Context) agentProviderStatus {
	models, err := a.listModels(ctx, false)
	switch {
	case errors.Is(err, errClaudeAuth):
		return agentProviderStatus{Status: "API key rejected"}
	case err != nil:
		return agentProviderStatus{Status: "Could not verify API key"}
	case len(models) == 0:
		return agentProviderStatus{Status: "API key verified · No models returned", Ready: true}
	default:
		return agentProviderStatus{Status: "API key verified", Models: models, Ready: true}
	}
}

// The Messages API is stateless. Replay only a bounded, contiguous set of
// turns with the same provider and explicit app scope. Prior raw app data
// lives in neither this replay nor the note's settings.
func claudeHistory(r *dailyRecord, current *agentRun) []claudeMessage {
	history := r.Agent.History
	start := len(history)
	for start > max(0, len(history)-6) {
		prior := history[start-1]
		if prior.Agent == nil || prior.Agent.Engine != claudeAgent || prior.Agent.App != current.App || prior.Agent.ContextVersion != current.ContextVersion {
			break
		}
		start--
	}
	messages := make([]claudeMessage, 0, (len(history)-start)*2+1)
	for _, prior := range history[start:] {
		if prior.Delivered && prior.Text != "" {
			messages = append(messages, claudeMessage{"user", trimRunes(prior.Input, 4000)}, claudeMessage{"assistant", trimRunes(prior.Text, 4000)})
		}
	}
	return messages
}

func (p *claudeProvider) run(parent context.Context, job dailyJob, _, checkpoint string) codexResult {
	ctx, cancel := context.WithTimeout(parent, 3*time.Minute)
	defer cancel()
	if data, err := os.ReadFile(checkpoint); err == nil {
		var result codexResult
		if json.Unmarshal(data, &result) != nil || result.Thread != p.thread || result.Text == "" || result.Err != nil {
			return codexResult{Err: errors.New("Could not read the saved Claude reply.")}
		}
		return result
	} else if !os.IsNotExist(err) {
		return codexResult{Err: errors.New("Could not check the saved Claude reply.")}
	}
	model := job.Agent.Model
	if model == "" || p.appInput != nil {
		models, err := p.api.listModels(ctx, true)
		if err != nil {
			return codexResult{Err: err}
		}
		if model == "" {
			if len(models) == 0 {
				return codexResult{Err: errors.New("No Claude models are available.")}
			}
			model = models[0].ID
		}
	}
	if p.appInput != nil {
		appContext, err := p.appInput(ctx)
		if err != nil {
			return codexResult{Err: err}
		}
		job.Input += appContext
	}
	payload := struct {
		Model        string          `json:"model"`
		System       string          `json:"system"`
		MaxTokens    int             `json:"max_tokens"`
		Messages     []claudeMessage `json:"messages"`
		OutputConfig *claudeOutput   `json:"output_config,omitempty"`
	}{
		Model: model, System: agentInstructions(job), MaxTokens: 4096,
		Messages: append(slices.Clone(p.history), claudeMessage{"user", job.Input}),
	}
	if job.Agent.Effort != "" {
		payload.OutputConfig = &claudeOutput{Effort: job.Agent.Effort}
	}
	var response struct {
		ID         string
		StopReason string `json:"stop_reason"`
		Content    []struct{ Type, Text string }
	}
	if err := p.api.request(ctx, http.MethodPost, "/v1/messages", payload, &response); err != nil {
		return codexResult{Err: err}
	}
	var text strings.Builder
	for _, content := range response.Content {
		if content.Type == "text" {
			if text.Len() > 0 {
				text.WriteByte('\n')
			}
			text.WriteString(content.Text)
		}
	}
	if response.StopReason != "end_turn" || strings.TrimSpace(text.String()) == "" {
		return codexResult{Err: errors.New("Claude did not return a complete text reply.")}
	}
	result := agentOutput(codexResult{Thread: p.thread, Turn: response.ID}, text.String(), false)
	if err := writeDailyJSON(checkpoint, result); err != nil {
		return codexResult{Err: errors.New("Could not save the Claude reply.")}
	}
	return result
}
