package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

type sourceReceipt struct {
	ID, Digest string
}

type sourceProposal struct {
	ID, Title, Why, Prepare, Question string
}

func pendingSourceContext(items []sourceContextItem, reviewed []sourceReceipt) []sourceContextItem {
	prior := make(map[string]string, len(reviewed))
	for _, entry := range reviewed {
		prior[entry.ID] = entry.Digest
	}
	var pending []sourceContextItem
	for _, item := range boundedSourceContext(items) {
		if entry := contextReceipt(item); prior[entry.ID] != entry.Digest {
			pending = append(pending, item)
			if len(pending) == 6 {
				break
			}
		}
	}
	return pending
}

func contextReceipt(item sourceContextItem) sourceReceipt {
	return sourceReceipt{item.ID, fmt.Sprintf("%x", sha256.Sum256([]byte(item.Excerpt)))}
}

func reviewSource(ctx context.Context, build func() (*codexBridge, error), checkpoint string, source mcpTaskSource, items []sourceContextItem) ([]sourceProposal, error) {
	bridge, err := build()
	if err != nil {
		return nil, err
	}
	input, _ := json.Marshal(struct {
		Purpose string              `json:"purpose"`
		Context []sourceContextItem `json:"context"`
	}{source.Purpose, items})
	job := dailyJob{ID: newUUID(), Planning: true, SourceReview: true, Input: string(input)}
	defer os.Remove(checkpoint)
	result := bridge.run(ctx, job, "", checkpoint)
	if result.Err != nil {
		return nil, result.Err
	}
	return decodeSourceProposals(result.Text, items)
}

func decodeSourceProposals(answer string, items []sourceContextItem) ([]sourceProposal, error) {
	invalid := errors.New("Codex returned an invalid source review. Try reviewing the source again.")
	answer = strings.TrimSpace(answer)
	if inner, ok := strings.CutPrefix(answer, "```json"); ok {
		answer = strings.TrimSpace(strings.TrimSuffix(inner, "```"))
	}
	var response struct{ Proposals *[]sourceProposal }
	decoder := json.NewDecoder(strings.NewReader(answer))
	decoder.DisallowUnknownFields()
	var extra any
	if len(answer) > 8192 || decoder.Decode(&response) != nil || decoder.Decode(&extra) != io.EOF ||
		response.Proposals == nil || len(*response.Proposals) > 6 {
		return nil, invalid
	}
	known := make(map[string]bool, len(items))
	for _, item := range items {
		known[item.ID] = true
	}
	for i := range *response.Proposals {
		p := &(*response.Proposals)[i]
		p.Title, p.Why = sourceLine(p.Title), sourceLine(p.Why)
		p.Prepare, p.Question = sourceLine(p.Prepare), sourceLine(p.Question)
		if !known[p.ID] || len(p.Title) < 4 || len(p.Title) > 160 || len(p.Why) < 4 || len(p.Why) > 320 ||
			len(p.Prepare) > 240 || len(p.Question) > 240 || (p.Prepare == "" && p.Question == "") {
			return nil, invalid
		}
		delete(known, p.ID)
		if p.Prepare != "" && (!isPreparationProposal(p.Prepare) || actionNeedsReview(p.Prepare)) {
			p.Prepare = ""
			if p.Question == "" {
				p.Question = "What should Grove prepare for your review?"
			}
		}
		if p.Question == "" && actionNeedsReview(p.Title) {
			p.Question = "Confirm the next step before taking action outside Grove."
		}
	}
	return *response.Proposals, nil
}

func sourceLine(text string) string { return strings.Join(strings.Fields(text), " ") }

func sourceProposalTasks(source mcpTaskSource, seen []sourceContextItem, proposals []sourceProposal, day string) []sourceTask {
	byID := make(map[string]sourceContextItem, len(seen))
	for _, item := range seen {
		byID[item.ID] = item
	}
	var tasks []sourceTask
	for _, proposal := range proposals {
		item, ok := byID[proposal.ID]
		if !ok {
			continue
		}
		tasks = append(tasks, sourceTask{
			ID:    "source-proposal:" + source.recordKey() + ":" + item.ID,
			Title: proposal.Title, Captured: day, Status: "open", URL: item.URL,
			Proposal: &proposal, SourceName: source.label(),
		})
	}
	return tasks
}

func mergeSourceReceipts(items []sourceContextItem, previous []sourceReceipt) []sourceReceipt {
	out := make([]sourceReceipt, 0, min(512, len(items)+len(previous)))
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		out = append(out, contextReceipt(item))
		seen[item.ID] = true
	}
	for _, receipt := range previous {
		if len(out) >= 512 {
			break
		}
		if !seen[receipt.ID] {
			out = append(out, receipt)
		}
	}
	return out
}
