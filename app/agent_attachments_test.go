package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

func attachmentFixturePDF(t *testing.T, line string) string {
	t.Helper()
	var pdf bytes.Buffer
	io.WriteString(&pdf, "%PDF-1.4\n")
	stream := "BT /F1 12 Tf 72 700 Td (" + line + ") Tj ET"
	nodes := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
	}
	var offsets []int
	for i, node := range nodes {
		offsets = append(offsets, pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, node)
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(nodes)+1)
	for _, off := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(nodes)+1, xref)
	path := filepath.Join(t.TempDir(), "requirements.pdf")
	if err := os.WriteFile(path, pdf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAttachmentExtractsPDFAndOfficeText(t *testing.T) {
	data, err := os.ReadFile(attachmentFixturePDF(t, "Violet lighthouse"))
	if err != nil {
		t.Fatal(err)
	}
	text, truncated, err := extractAttachmentText(data, ".pdf")
	if err != nil || truncated || !strings.Contains(text, "Violet lighthouse") {
		t.Fatalf("PDF got %q, %v, %v", text, truncated, err)
	}

	office := func(ext string, entries map[string]string, expect string) {
		t.Helper()
		var data bytes.Buffer
		z := zip.NewWriter(&data)
		for name, body := range entries {
			part, err := z.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(part, body); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		text, truncated, err := extractAttachmentText(data.Bytes(), ext)
		if err != nil || truncated || !strings.Contains(text, expect) {
			t.Fatalf("%s got %q, %v, %v", ext, text, truncated, err)
		}
	}
	office(".docx", map[string]string{"word/document.xml": `<body><p><r><t>Prototype brief</t></r></p></body>`}, "Prototype brief")
	office(".pptx", map[string]string{"ppt/slides/slide1.xml": `<slide><p><r><t>Review board</t></r></p></slide>`}, "Review board")
	office(".xlsx", map[string]string{
		"xl/sharedStrings.xml":     `<sst><si><t>Budget</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row><c r="A1" t="s"><v>0</v></c><c r="B1"><v>42</v></c></row></sheetData></worksheet>`,
	}, "A1 Budget\nB1 42")
	office(".zip", map[string]string{"project/manifest.txt": "demo"}, "project/manifest.txt")
}

func TestQueuedAgentHandoffGetsThePreviousResultAndSharedFile(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Design.md": "- Prepare launch\n  id:: " + agentTestAnchor + "\n  - Acceptance conditions\n  - \n  - \n- Unrelated feature\n"})
	a, s := h.a, h.a.daily
	fakeCodex(t, h)
	writer := addTestAgent(t, s, "writer", "")
	reviewer := addTestAgent(t, s, "reviewer", "")
	a.show(place{p: a.g.find("Design")})
	h.tt.SetSize(1160, 700)
	h.tt.Frame()

	f := filepath.Join(t.TempDir(), "scope.csv")
	if err := os.WriteFile(f, []byte("item,units\nTeal,42\n"), 0600); err != nil {
		t.Fatal(err)
	}
	target, ok := h.tt.Find("Prepare launch")
	if !ok || !h.tt.DropFiles(target.X+target.W/2, target.Y+target.H/2, f) {
		t.Fatal("outline block did not accept a native file drop")
	}
	p, root := a.g.block(agentTestAnchor)
	deadline := time.Now().Add(4 * time.Second)
	for len(root.Children) < 4 && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
		h.tt.Advance(120 * time.Millisecond)
	}
	h.shown("File · scope.csv")

	first, second := root.Children[1], root.Children[2]
	s.planning = make(chan codexResult)
	send := func(child *core.Block, text string) {
		a.edit(child, 0)
		h.tt.Frame()
		h.typeEach(text)
		h.shown("with 1 file")
		h.key(0, ui.KeyEnter)
		h.tt.Frame()
	}
	send(first, "@writer Draft the launch plan.")
	send(second, "@reviewer Check the plan against the acceptance conditions.")
	s.planning = nil
	h.tt.Frame()
	c1, c2 := s.agentThreadAt(first.ID), s.agentThreadAt(second.ID)
	if c1 == nil || c2 == nil || c1.Agent.ProfileID != writer.ID || c2.Agent.ProfileID != reviewer.ID {
		t.Fatal("mentions did not dispatch to the intended agents")
	}
	finishFakeDaily(t, h)
	finishFakeDaily(t, h)
	if c1.Thread == c2.Thread || c1.Job.Agent.Objective != c2.Job.Agent.Objective || c1.Job.Agent.Objective != root.ID {
		t.Fatal("agents should keep separate provider threads on one objective")
	}
	if c2.Job.State != "Ready" || !strings.Contains(c2.Job.ObjectiveContext, "@writer:") ||
		!strings.Contains(c2.Job.ObjectiveContext, "Acceptance conditions") ||
		strings.Contains(c2.Job.ObjectiveContext, "Unrelated feature") ||
		strings.Contains(c2.Job.ObjectiveContext, "@reviewer Check") {
		t.Fatalf("reviewer scope: %q", c2.Job.ObjectiveContext)
	}
	files := c2.Job.Agent.Files
	if len(files) != 1 || files[0].Name != "scope.csv" {
		t.Fatalf("shared files: %+v", files)
	}
	bridge := codexBridge{imageRoot: a.dir, project: t.TempDir(), work: t.TempDir()}
	manifest, err := bridge.fileInput(files)
	if err != nil || !strings.Contains(manifest, "Teal,42") {
		t.Fatalf("file manifest %q %v", manifest, err)
	}
	stage := filepath.Join(bridge.work, attachmentDirectory, "file-1.csv")
	if data, err := os.ReadFile(stage); err != nil || string(data) != "item,units\nTeal,42\n" {
		t.Fatalf("staged bytes %q %v", data, err)
	}
	if info, err := os.Stat(stage); err != nil || info.Mode().Perm()&0222 != 0 {
		t.Fatalf("staging was not read-only: %v", err)
	}
	if p.doc.PathOf(root) == nil {
		t.Fatal("handoff displaced its source objective")
	}
}

func TestQueuedHandoffKeepsBuiltInAgentSubmissionOrder(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Design.md": "- TODO Draft the plan\n  id:: " + agentTestAnchor + "\n  - \n  - \n"})
	a, s := h.a, h.a.daily
	fakeCodex(t, h)
	addTestAgent(t, s, "reviewer", "")
	a.show(place{p: a.g.find("Design")})
	h.tt.Frame()
	_, root := a.g.block(agentTestAnchor)
	first, second := root.Children[0], root.Children[1]
	s.planning = make(chan codexResult)
	for i, mention := range []string{"@agent Draft the plan.", "@reviewer Check the preceding answer."} {
		a.edit([]*core.Block{first, second}[i], 0)
		h.tt.Frame()
		h.typeEach(mention)
		h.key(0, ui.KeyEnter)
		h.tt.Frame()
	}
	s.planning = nil
	h.tt.Frame()
	if s.active != root.ID {
		t.Fatal("the later named agent ran ahead of the first built-in turn")
	}
	finishFakeDaily(t, h)
	finishFakeDaily(t, h)
	if next := s.agentThreadAt(second.ID); next == nil || !strings.Contains(next.Job.ObjectiveContext, "@agent: Draft agenda") {
		t.Fatal("the named agent did not receive the completed built-in reply")
	}
}
