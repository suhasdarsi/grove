package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestGroveCodeShots renders the Grove's-code surfaces headlessly, light
// and dark, for design review (DESIGN-self-build):
//
//	GROVE_CODE_SHOTS=/tmp/grove-code CGO_ENABLED=0 go test ./app -run TestGroveCodeShots
func TestGroveCodeShots(t *testing.T) {
	out := os.Getenv("GROVE_CODE_SHOTS")
	if out == "" {
		t.Skip("set GROVE_CODE_SHOTS to render the headless Grove's-code screens")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	const (
		parent  = "6f1f0a8e-0000-4000-8000-000000000001"
		changeA = "6f1f0a8e-0000-4000-8000-00000000000a"
		changeB = "6f1f0a8e-0000-4000-8000-00000000000b"
		publish = "6f1f0a8e-0000-4000-8000-00000000000c"
	)
	source := filepath.Join(t.TempDir(), "Grove Source", "grove")
	page := "- Grove work\n  id:: " + parent + "\n" +
		"  - @grove make the table header rule lighter in dark mode\n    id:: " + changeA + "\n" +
		"    - @grove: Changed md_table.go: the header rule now uses divider at 60% in dark. Checks pass.\n      id:: " + importedID("reply:jobA") + "\n" +
		"  - @grove keep the agent avatar when its file is missing\n    id:: " + changeB + "\n" +
		"  - @grove push to prod\n    id:: " + publish + "\n"
	for _, dark := range []bool{false, true} {
		mode := pick(dark, "dark", "light")
		h := dailyHarness(t, map[string]string{"pages/Design.md": page})
		h.tt.SetSize(1100, 640)
		h.tt.SetScale(1.5)
		h.tt.SetTitleBar(lightsBar)
		h.tt.SetDark(dark)
		a := h.a
		a.prefs.GroveSource = source
		run := func(id, child, mention string, g *groveRun) *dailyJob {
			return &dailyJob{ID: id, Parent: parent, Child: child, State: "Ready",
				Agent: &agentRun{Handle: "grove", Label: "Grove", Engine: codexAgent, Project: source, Mention: mention}, Grove: g}
		}
		jobA := run("jobA", changeA, "@grove make the table header rule lighter in dark mode",
			&groveRun{Commit: "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678", Base: "0f0e0d0c0b0a09080706050403020100ffeeddcc"})
		jobB := run("jobB", changeB, "@grove keep the agent avatar when its file is missing",
			&groveRun{Base: "0f0e0d0c0b0a09080706050403020100ffeeddcc", Attempt: 1})
		jobC := run("jobC", publish, "@grove push to prod", &groveRun{Publish: true})
		a.daily.GroveHistory = map[string]*dailyJob{"a": jobA}
		p := a.g.find("Design")
		a.show(place{p: p})
		capture := func(name string) {
			t.Helper()
			a.version++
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
		capture("01-finished-change")

		a.daily.GroveHistory["b"] = jobB
		a.groveJobState(jobB, "Failed", "A check fails: go test.")
		capture("02-failed-change")

		a.daily.GroveHistory["c"] = jobC
		a.groveJobState(jobC, groveReleaseReady, "")
		plan := &groveReleasePlan{Source: source, Version: "0.10.4", PatchVersion: "0.10.4", MinorVersion: "0.11.0",
			Changes: []groveOutgoingChange{
				{ID: "a1b2c3d4", Subject: "Lighter table header rule in dark mode", Date: "2026-12-01T09:12:00Z", Block: changeA},
				{ID: "b2c3d4e5", Subject: "Agent avatar keeps its place when the file is missing", Date: "2026-12-01T08:40:00Z", Block: changeB},
				{ID: "c3d4e5f6", Subject: "Catch-up frame matches the outline indent", Date: "2026-11-30T18:03:00Z"},
			}}
		a.groveRelease = &groveReleasePrompt{job: jobC, plan: plan, version: "0.10.4",
			line: "Lighter table rules in dark mode; agent avatar fix; catch-up indent"}
		capture("03-publish-confirm")

		a.groveRelease = nil
		a.groveOperation = &groveOperation{}
		a.groveReleaseJob, a.groveReleaseVer = jobC, "0.10.4"
		jobC.Grove.ReleaseStage = groveReleaseBuilding
		a.groveJobState(jobC, grovePublishing, groveReleaseBuilding.line("0.10.4"))
		capture("04-publish-progress")

		a.groveOperation, a.groveReleaseJob, a.groveReleaseVer = nil, nil, ""
		jobC.Grove.ReleaseStage, jobC.Grove.ReleaseVersion = "", "0.10.4"
		jobC.Grove.ReleaseURL = "https://github.com/" + groveRepo + "/releases/tag/v0.10.4"
		jobA.Grove.ReleaseVersion, jobA.Grove.ReleaseURL = "0.10.4", jobC.Grove.ReleaseURL
		a.groveJobState(jobC, "Ready", "")
		capture("05-published")

		a.groveDiff = &groveChangeDetails{Commit: jobA.Grove.Commit,
			Files: []string{"M\tapp/md_table.go", "M\tapp/theme.go", "A\tapp/md_table_test.go"},
			Diff: "diff --git a/app/md_table.go b/app/md_table.go\n@@ -84,7 +84,7 @@ func (a *app) tableRule(p *ui.Painter, rc ui.Rect) {\n" +
				"-\tp.Fill(rule, a.th.divider, 0)\n+\tp.Fill(rule, a.th.divider.Alpha(pick(a.dark, 0.6, 1)), 0)\n"}
		a.groveDiffJob = jobA
		capture("06-show-what-changed")
		a.groveDiffOpen = true
		capture("06b-show-what-changed-open")

		a.groveDiff, a.groveDiffJob, a.groveDiffOpen = nil, nil, false
		jobC.Grove.ReleaseURL, jobC.Grove.ReleaseVersion = "", ""
		jobA.Grove.ReleaseURL, jobA.Grove.ReleaseVersion = "", ""
		jobC.Grove.ReleaseFailure = &groveFailure{Kind: groveNotSignedIn, Message: "GitHub is not signed in on this Mac."}
		a.groveJobState(jobC, "Failed", "GitHub is not signed in on this Mac. Nothing was sent.")
		capture("07-not-published")
	}
}
