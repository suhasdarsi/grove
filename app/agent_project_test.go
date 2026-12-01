package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

func TestLinkedCheckoutMentionsNestAndContinue(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Grove.md": "- TODO Add Teal to Supertags\n  id:: " + agentTestAnchor + "\n  - \n- Separate feature\n",
	})
	a, s := h.a, h.a.daily
	fakeCodex(t, h)
	builder, err := s.saveAgent(agentProfile{Handle: "builder", Name: "Builder", Engine: codexAgent})
	if err != nil {
		t.Fatal(err)
	}
	checkout := t.TempDir()
	if err := os.Mkdir(filepath.Join(checkout, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	checkout, err = projectCheckout(checkout, a.dir, filepath.Dir(s.path))
	if err != nil {
		t.Fatal(err)
	}
	p := a.g.find("Grove")
	if !a.setProjectFolder(p.rel, checkout) {
		t.Fatal("failed to save the checkout")
	}
	a.show(place{p: p})
	h.tt.Frame()
	anchor := p.doc.Blocks[0]

	run := func(child *core.Block, mention string) (*dailyRecord, *core.Block) {
		t.Helper()
		a.edit(child, 0)
		h.tt.Frame()
		h.typeEach(mention)
		h.key(0, ui.KeyEnter)
		h.tt.Frame()
		finishFakeDaily(t, h)
		record := s.agentThreadAt(child.ID)
		if record == nil || record.Agent.ProfileID != builder.ID || record.Job.Agent.Project != checkout || !record.Job.Delivered {
			t.Fatalf("unexpected code run: %+v", record)
		}
		_, reply := a.g.block(importedID("reply:" + record.Job.ID))
		if _, status := a.g.block(importedID("status:" + record.Job.ID)); status != nil {
			t.Fatal("finished code run left a second status row")
		}
		if !immediateDailyChild(p, child, reply) || len(reply.Children) != 0 ||
			reply.Content != "@builder: Draft agenda Review the action owners." {
			t.Fatalf("expected one nested reply containing the full result: %+v", reply)
		}
		return record, reply
	}

	first, reply := run(anchor.Children[0], "@builder Add the color")
	thread := first.Thread
	follow := core.AppendBlock(p.doc, reply, "")
	a.dailyEdit(p)
	h.tt.Frame()
	continued, _ := run(follow, "@builder Test the result")
	if continued != first || continued.Thread != thread || len(first.Agent.History) != 1 {
		t.Fatal("the nested mention did not continue the thread")
	}
	if !strings.Contains(continued.Job.Input, "Add Teal to Supertags") ||
		strings.Contains(continued.Job.Input, "Separate feature") {
		t.Fatal("the run did not receive just its own outline context")
	}

	other := core.AppendBlock(p.doc, p.doc.Blocks[1], "@builder Do the separate feature")
	a.dailyEdit(p)
	if err := a.dailySave(p); err != nil {
		t.Fatal(err)
	}
	a.runSavedAgentMention(p, other, other.Content)
	queued := s.agentThreadAt(other.ID)
	if queued == nil || queued == first || queued.Job.State != "Queued" {
		t.Fatal("a sibling feature did not start a new thread")
	}
	if !a.setProjectFolder(p.rel, "") {
		t.Fatal("failed to unlink checkout")
	}
	h.tt.Frame()
	if queued.Job.State != "Failed" || !strings.Contains(queued.Job.Error, "linked checkout changed") || s.active != "" {
		t.Fatalf("the revoked run reached the provider: %+v", queued.Job)
	}
}
