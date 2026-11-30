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

const planningPrefix = "Plan daily actions from these task excerpts:\n"

type dailyPlan struct {
	ID       string `json:"id"`
	Group    string `json:"group"`
	Action   string `json:"action"`
	Expected string `json:"expected"`
	Question string `json:"question"`
}

type planCandidate struct {
	ID      string `json:"id"`
	Hash    string `json:"hash"`
	Excerpt string `json:"excerpt"`
}

type planBatch struct {
	ID         string
	Candidates []planCandidate
}

func decodeDailyPlans(answer string, candidates []planCandidate) ([]dailyPlan, error) {
	invalid := errors.New("Codex returned an invalid action plan. Try suggesting actions again")
	// A fenced JSON response is conventional in chat. Only one JSON
	// document is accepted, with exactly one entry per supplied ID.
	answer = strings.TrimSpace(answer)
	if inner, ok := strings.CutPrefix(answer, "```json"); ok {
		answer = strings.TrimSpace(strings.TrimSuffix(inner, "```"))
	}
	var response struct {
		Plans []dailyPlan `json:"plans"`
	}
	decoder := json.NewDecoder(strings.NewReader(answer))
	decoder.DisallowUnknownFields()
	var extra json.RawMessage
	if len(answer) > 8192 || decoder.Decode(&response) != nil || decoder.Decode(&extra) != io.EOF || len(response.Plans) != len(candidates) {
		return nil, invalid
	}
	unused := make(map[string]bool, len(candidates))
	for _, c := range candidates {
		unused[c.ID] = true
	}
	for i := range response.Plans {
		p := &response.Plans[i]
		p.Action = strings.Join(strings.Fields(p.Action), " ")
		p.Expected = strings.Join(strings.Fields(p.Expected), " ")
		p.Question = strings.Join(strings.Fields(p.Question), " ")
		if !unused[p.ID] || len(p.Action) < 8 || len(p.Action) > 360 || len(p.Expected) < 4 || len(p.Expected) > 240 || len(p.Question) > 280 {
			return nil, invalid
		}
		delete(unused, p.ID)
		switch p.Group {
		case "agent":
			if p.Question != "" {
				return nil, invalid
			}
		case "review":
			if p.Question == "" {
				return nil, invalid
			}
		default:
			return nil, invalid
		}
	}
	return response.Plans, nil
}

func (s *dailyState) planTargets() []dailyTask {
	var targets []dailyTask
	for _, t := range s.suggestions() {
		r := s.Records[t.ID]
		if r == nil || r.Plans[t.Hash].ID == "" {
			targets = append(targets, t)
		}
	}
	return targets
}

// Planning is a deliberate menu action. It never runs from refresh or
// the automatic preparation setting.
func (a *app) startDailyPlanning() {
	s := a.daily
	if s.path == "" || s.active != "" || s.planning != nil {
		return
	}
	batch := s.PlanPending
	if batch == nil {
		if a.editing != nil {
			a.syncText(a.text)
			a.flushEditing()
		}
		a.refreshDaily(a.clock().Format(dayLayout), false)
		batch = &planBatch{ID: newUUID()}
		for _, t := range s.planTargets() {
			p, b := a.g.block(t.ID)
			if b == nil {
				continue
			}
			if err := a.dailySave(p); err != nil {
				a.notice = "Could not save the tasks for planning."
				return
			}
			_, b = a.g.block(t.ID)
			if b == nil {
				continue
			}
			text := taskContext(b)
			if hash := fmt.Sprintf("%x", sha256.Sum256([]byte(text))); hash != t.Hash {
				s.force = true
				continue
			}
			batch.Candidates = append(batch.Candidates, planCandidate{ID: t.ID, Hash: t.Hash, Excerpt: trimRunes(text, 2400)})
		}
		if len(batch.Candidates) == 0 {
			a.notice = "The current tasks already have suggestions."
			return
		}
		s.PlanPending = batch
		if err := s.persist(); err != nil {
			s.PlanPending = nil
			a.notice = "Could not save the planning request."
			return
		}
	}
	bridge, err := s.buildBridge()
	if err != nil {
		a.notice = "Local suggestions are available. " + err.Error()
		return
	}
	type excerpt struct {
		ID   string `json:"id"`
		Text string `json:"excerpt"`
	}
	var excerpts []excerpt
	for _, candidate := range batch.Candidates {
		excerpts = append(excerpts, excerpt{candidate.ID, candidate.Excerpt})
	}
	data, _ := json.Marshal(excerpts)
	ctx, cancel := context.WithCancel(context.Background())
	s.planning, s.cancelPlanning = make(chan codexResult, 1), cancel
	ch := s.planning
	job := dailyJob{ID: batch.ID, Input: planningPrefix + string(data), Planning: true}
	checkpoint := s.checkpoint(batch.ID)
	go func() { ch <- bridge.run(ctx, job, "", checkpoint) }()
	a.notice = "Suggesting actions with Codex…"
}

func (a *app) finishDailyPlanning(result codexResult) {
	s := a.daily
	s.cancelPlanning()
	s.planning, s.cancelPlanning = nil, nil
	if result.Err != nil {
		a.notice = "Local suggestions are available. " + result.Err.Error()
		return // keep the request ID so Retry can recover a completed turn
	}
	batch := s.PlanPending
	plans, err := decodeDailyPlans(result.Text, batch.Candidates)
	if err != nil {
		s.PlanPending = nil
		if s.persist() != nil {
			s.PlanPending = batch
		}
		a.notice = err.Error()
		return
	}
	byID := make(map[string]dailyPlan, len(plans))
	for _, p := range plans {
		byID[p.ID] = p
	}
	for _, c := range batch.Candidates {
		r := s.record(c.ID)
		if r.Plans == nil {
			r.Plans = map[string]dailyPlan{}
		}
		r.Plans[c.Hash] = byID[c.ID]
	}
	s.PlanPending = nil
	if s.persist() != nil {
		s.PlanPending = batch
		for _, c := range batch.Candidates {
			delete(s.record(c.ID).Plans, c.Hash)
		}
		a.notice = "Could not save the Codex plan. Retry to recover it."
		return
	}
	_ = os.Remove(s.checkpoint(batch.ID))
	s.force = true
	a.notice = ""
}

// Only Grove's local gate can allow preparation. A model can route an
// allowed task to review or propose wording, but cannot grant access.
func (s *dailyState) applyPlan(t *dailyTask) {
	r := s.Records[t.ID]
	if r == nil {
		return
	}
	p := r.Plans[t.Hash]
	if p.ID != t.ID {
		return
	}
	t.Planned = true
	t.Plan = fmt.Sprintf("%s Expected: %s", p.Action, p.Expected)
	if p.Group == "review" || t.Group != "agent" || !isPreparationProposal(p.Action) || actionNeedsReview(p.Action+" "+p.Expected) {
		t.Group = "review"
		question := p.Question
		if question == "" {
			question = "What should the draft for “" + trimRunes(t.Title, 100) + "” include?"
		}
		t.Plan += " Review: " + question
	}
}

func isPreparationProposal(action string) bool {
	lower := strings.ToLower(action)
	for _, prefix := range []string{"draft ", "summarize ", "compare ", "review ", "research ", "prepare ", "outline ", "list ", "extract "} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}
