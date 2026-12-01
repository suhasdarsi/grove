package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestGroveShowsTrustedLegacyReplyAuthorsAfterRenameAndReopen(t *testing.T) {
	builtIn, named, history, recovered := newUUID(), newUUID(), newUUID(), newUUID()
	note := "- Codex: Built-in draft\n  id:: " + importedID("reply:"+builtIn) + "\n" +
		"- Default agent: Named draft with [[Plan]]\n  id:: " + importedID("reply:"+named) + "\n" +
		"- Default agent: Earlier turn\n  id:: " + importedID("reply:"+history) + "\n" +
		"- Recovered Default agent draft: Saved draft\n  id:: " + importedID("recover:"+recovered) + "\n" +
		"- Default agent: Unverified author\n  id:: " + newUUID() + "\n"
	h := dailyHarness(t, map[string]string{"pages/Drafts.md": note})
	s := h.a.daily
	editor, err := s.saveAgent(agentProfile{Handle: "editor", Name: "Default agent", Engine: codexAgent})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.saveAgent(agentProfile{Handle: "other", Name: editor.Name, Engine: codexAgent}); err != nil {
		t.Fatal(err)
	}
	s.Records["built-in"] = &dailyRecord{Job: &dailyJob{ID: builtIn, Child: "instruction", Text: "Built-in draft", Delivered: true}}
	legacyRun := &agentRun{Label: editor.Name, Mention: "@editor Prepare copy"}
	s.Records["named"] = &dailyRecord{
		Agent: &agentThread{ID: "named", ProfileID: editor.ID, History: []*dailyJob{
			{ID: history, Agent: legacyRun, Text: "Earlier turn", Delivered: true},
			{ID: recovered, Agent: legacyRun, Text: "Saved draft", Delivered: true},
		}},
		Job: &dailyJob{ID: named, Agent: legacyRun, Text: "Named draft with [[Plan]]", Delivered: true},
	}
	editor.Handle = "copy-editor"
	if _, err := s.saveAgent(editor); err != nil {
		t.Fatal(err)
	}
	reopenDaily(t, h.a, s.path)
	h.a.show(place{p: h.a.g.find("Drafts")})
	h.tt.Frame()
	h.shown("@agent: Built-in draft", "@copy-editor: Named draft with [[Plan]]",
		"@copy-editor: Earlier turn", "Recovered draft from @copy-editor: Saved draft",
		"Default agent: Unverified author")
	if got := h.file(); got != note {
		t.Fatalf("display attribution rewrote the saved reply: %q", got)
	}

	_, b := h.a.g.block(importedID("reply:" + named))
	for _, r := range h.a.noteRuns(b) {
		if r.target == "Plan" {
			if got := string([]rune(b.Content)[r.src0:r.src1]); got == "Plan" {
				return
			}
		}
	}
	t.Fatal("the renamed label displaced the reply's link source offsets")
}

func TestTypedNamedAgentAutocompleteNeedsEnterToSubmitTheCompletedMention(t *testing.T) {
	for _, typed := range []string{"@editor", "@ed"} {
		t.Run(typed, func(t *testing.T) {
			h := dailyHarness(t, map[string]string{"pages/Example.md": "- Draft\n  id:: " + agentTestAnchor + "\n  - \n"})
			s := h.a.daily
			fakeCodex(t, h)
			editor := addTestAgent(t, s, "editor", "")
			h.a.focusDaily(agentTestAnchor)
			h.tt.Frame()
			_, task := h.a.g.block(agentTestAnchor)
			child := task.Children[0]
			h.a.edit(child, 0)
			h.tt.Frame()
			h.typeEach(typed)
			if h.a.ac == nil || h.a.ac.kind != tokAgent || len(s.Records) != 0 {
				t.Fatal("expected open autocomplete without submission")
			}
			h.key(0, ui.KeyEnter)
			h.tt.Frame()
			if typed == "@ed" {
				if strings.TrimSpace(child.Content) != "@editor" || len(s.Records) != 0 {
					t.Fatal("the first Enter should only complete the partial handle")
				}
				h.key(0, ui.KeyEnter)
				h.tt.Frame()
			}
			finishFakeDaily(t, h)
			r := s.agentThreadAt(child.ID)
			if r == nil || r.Agent.ProfileID != editor.ID || !r.Job.Delivered {
				t.Fatal("the completed mention did not submit")
			}
			h.shown("@editor: ")
		})
	}
}
