package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

const powerShotPage = "- Prepare the beta launch checklist\n  id:: " + agentTestAnchor + "\n" +
	"- TODO Send the beta invite to the design partners\n" +
	"- TODO Review the pricing page copy\n" +
	"- Open questions from Monday's review\n"

// TestAgentPowerShots renders the agent-power surfaces headlessly: the
// agent note's Works on line and the access menu in Agent settings, a run in
// progress, a run waiting on a question, Today's catch-up and the Board's
// Needs you, and a finished run with its result line and change list.
func TestAgentPowerShots(t *testing.T) {
	out := os.Getenv("GROVE_AGENT_POWER_SHOTS")
	if out == "" {
		t.Skip("set GROVE_AGENT_POWER_SHOTS to render the agent-power surfaces")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	dark := os.Getenv("GROVE_AGENT_POWER_DARK") != ""
	mode := pick(dark, "dark", "light")
	setup := func() (*harness, agentProfile, string) {
		h := dailyHarness(t, map[string]string{
			"pages/Launch plan.md":   powerShotPage,
			"journals/2026_12_01.md": "- Standup notes\n- TODO Book the venue for the beta dinner\n",
		})
		h.tt.SetSize(1200, 820)
		h.tt.SetScale(1.5)
		h.tt.SetTitleBar(lightsBar)
		h.tt.SetDark(dark)
		root := fakeCodex(t, h)
		h.a.pickProject = func(string) string { return "" } // the real Mac picker; never opened here
		p, err := h.a.daily.saveAgent(agentProfile{Handle: "builder", Name: "Builder", Role: "Builds and checks the launch site",
			Engine: codexAgent, Avatar: "🛠️", Access: agentAccess{Level: agentThisMac}, Instructions: "Keep the answer short."})
		if err != nil {
			t.Fatal(err)
		}
		h.a.navigate(place{p: h.a.g.find("Launch plan")})
		h.tt.Frame()
		return h, p, root
	}
	capture := func(h *harness, name string) {
		t.Helper()
		h.tt.Frame()
		h.tt.Advance(300 * time.Millisecond)
		h.tt.Frame()
		file, err := os.Create(filepath.Join(out, name+"-"+mode+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(file, h.tt.Image()); err != nil {
			file.Close()
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}

	// 1. The agent note's Works on line, then Agent settings with the
	// access menu open on This Mac.
	{
		h, p, _ := setup()
		h.a.openAgentNote(p, false)
		h.tt.Frame()
		capture(h, "01a-agent-note-works-on")
		h.a.navigate(place{agents: true, agentID: p.ID})
		h.a.editAgentProfile(p)
		// The tester cannot draw the system menu, so this shot draws it in
		// the window; the items and their order are the real ones.
		h.tt = ui.NewTester(func(c *ui.Context) {
			c.SetMenuPresentation(ui.PopoverMenus)
			h.a.view(c)
		}, 1200, 1180)
		h.tt.SetScale(1.5)
		h.tt.SetTitleBar(lightsBar)
		h.tt.SetDark(dark)
		h.tt.Frame()
		capture(h, "01b-agent-settings")
		h.click("This Mac")
		if got := h.tt.Menu(); len(got) < 3 || got[0] != "Notes only" || got[2] != "This Mac" {
			t.Fatalf("access menu = %q", got)
		}
		capture(h, "01c-agent-settings-menu")
	}

	// 2. A run in progress: status row, current step with its command, Stop.
	{
		h, _, root := setup()
		request := submitTestInstruction(t, h, agentTestAnchor, "@builder Grove power fixture child")
		r := h.a.daily.poweredRunAt(request.ID)
		waitAgentState(t, h, r.Job, "Running")
		tidyFixtureWords(h, request, r)
		t.Cleanup(func() { h.a.cancelAgent(r) })
		j := r.Job
		now := h.a.now
		j.StartedAt = now.Add(-134 * time.Second)
		zero := 0
		j.Activity = []agentStep{
			{ID: "s1", Kind: "readPage", Detail: "Launch plan", State: "completed", Started: now.Add(-130 * time.Second), Ended: now.Add(-128 * time.Second)},
			{ID: "s2", Kind: "readFile", Detail: "/Users/me/site/package.json", State: "completed", Started: now.Add(-120 * time.Second)},
			{ID: "s3", Kind: "command", Command: "npm install", State: "completed", Exit: &zero, Started: now.Add(-110 * time.Second)},
			{ID: "s4", Kind: "command", Command: "npm run build", State: "inProgress", Started: now.Add(-40 * time.Second)},
		}
		capture(h, "02-run-in-progress")
		h.click("Show 3 earlier steps")
		capture(h, "02b-run-in-progress-steps")
		stopFixtureChild(root)
	}

	// 3. A run waiting on a question, answered in the note; and 4. the
	// catch-up and Needs you with that question first.
	{
		h, _, _ := setup()
		request := submitTestInstruction(t, h, agentTestAnchor, "@builder Grove power fixture ask")
		r := h.a.daily.poweredRunAt(request.ID)
		waitAgentState(t, h, r.Job, agentWaiting)
		q := r.Job.Question
		q.Prompts[0].Question, q.Prompts[0].IsOther = "Which database should the waitlist use?", true
		q.Prompts[0].Options = []agentOption{{Label: "SQLite", Description: "One file next to the site"}, {Label: "Postgres", Description: "The hosted database"}}
		tidyFixtureWords(h, request, r)
		zero := 0
		r.Job.Activity = []agentStep{
			{ID: "s1", Kind: "readPage", Detail: "Launch plan", State: "completed"},
			{ID: "s2", Kind: "command", Command: "npm init -y", State: "completed", Exit: &zero},
		}
		h.tt.Frame()
		capture(h, "03-run-waiting-question")

		h.a.show(place{journal: true})
		h.tt.Frame()
		capture(h, "04a-today-catch-up")
		h.a.navigate(place{board: true})
		h.tt.Frame()
		h.click("Needs you")
		capture(h, "04b-board-needs-you")
	}

	// 5. A finished run: agent blocks marked, result line, Undo and the
	// change list.
	{
		h, _, _ := setup()
		a := h.a
		request := submitTestInstruction(t, h, agentTestAnchor, "@builder Grove power fixture ask")
		r := a.daily.poweredRunAt(request.ID)
		waitAgentState(t, h, r.Job, agentWaiting)
		a.answerAgent(r, r.Job.Question, agentAnswer{Values: map[string]string{"db": "SQLite"}})
		waitAgentState(t, h, r.Job, "Ready")
		notes := &agentNotesAccess{}
		for _, text := range []string{"Built the site with `npm run build`: 14 pages, no warnings",
			"Waitlist form saves to `waitlist.sqlite` next to the site",
			"Checked the invite links on staging; all six open"} {
			if _, err := notes.add(a, r, noteAdd{Parent: agentTestAnchor, Text: text}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := notes.task(a, r, noteAdd{Page: "Launch plan", Text: "Pick the beta dinner menu"}); err != nil {
			t.Fatal(err)
		}
		zero, one := 0, 1
		r.Job.Commands = []agentCommandRecord{
			{ID: "c1", Command: "npm install", State: "completed", Exit: &zero},
			{ID: "c2", Command: "npm run build", State: "completed", Exit: &zero},
			{ID: "c3", Command: "npx playwright test invites", State: "failed", Exit: &one, FailureTail: "1 failed: invite link 4 timed out"},
		}
		r.Job.WebLookups = 2
		tidyFixtureWords(h, request, r)
		capture(h, "05a-finished-run")
		h.click("Show what this run changed")
		capture(h, "05b-finished-run-changes")
	}
}

// tidyFixtureWords swaps the fake provider's test phrases for the words a
// real run would show; the run's state is untouched.
func tidyFixtureWords(h *harness, request *core.Block, r *dailyRecord) {
	h.a.stopEditing() // leave the request row, as after typing it
	h.tt.Frame()
	if _, b := h.a.g.block(request.ID); b != nil {
		request = b
	}
	request.Content = strings.NewReplacer("Grove power fixture ask", "Set up the beta waitlist and check the invite links",
		"Grove power fixture child", "Build the launch site and check the invite links").Replace(request.Content)
	if r.Job.Text == "Resumed the fixture." {
		r.Job.Text = "Built the site and added the waitlist; one invite check failed."
	}
	var walk func(bs []*core.Block)
	walk = func(bs []*core.Block) {
		for _, b := range bs {
			b.Content = strings.NewReplacer("Resumed the fixture.", "Built the site and added the waitlist; one invite check failed.",
				"Which database?", "Which database should the waitlist use?").Replace(b.Content)
			walk(b.Children)
		}
	}
	walk(request.Children)
	h.tt.Frame()
}

// stopFixtureChild kills the idle child the "child" fixture started.
func stopFixtureChild(root string) {
	raw, _ := os.ReadFile(filepath.Join(root, "child-pid"))
	if pid, _ := strconv.Atoi(string(raw)); pid > 1 {
		if proc, err := os.FindProcess(pid); err == nil {
			_ = proc.Kill()
		}
	}
}
