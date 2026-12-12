package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func publishGraph(t *testing.T) *harness {
	h := open(t, "pages/Orchard.md", map[string]string{
		"pages/Orchard.md":       "#Project\nOwner: hiddenOwner\n\nA field guide to **autumn**.\n\n- # First light\n- Start at [[Studio]] and continue to [[Confidential]].\n\t- Bring the *camera*.\n- secret branch\n  private:: true\n\t- secret child\n- A letter\n  internal:: hiddenField\n- <script>alert(1)</script>\n- [Read](https://example.com) and [Other](https://example.org)\n- ![Map](file:///hiddenFile)\n- ((hiddenID))\n- `Code`\n- ```mermaid\n  graph TD\n    A --> B\n  ```\n",
		"pages/Studio.md":        "- **Studio tour**\n- TODO Check the printer\n",
		"pages/Confidential.md":  "- hiddenBody [[Studio]]\n",
		"pages/Private.md":       "private:: true\n\n- private page\n",
		"pages/Project.md":       "- Supertag fields\n  supertag-template:: true\n\t- Owner: hiddenDefault\n",
		"journals/2026_12_12.md": "- hiddenJournal\n",
	})
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.tt.Frame()
	return h
}

func TestPublishSubset(t *testing.T) {
	h := publishGraph(t)
	selection := map[string]bool{"pages/Orchard.md": true, "pages/Studio.md": true}
	s, err := h.a.buildSite("Field <notes>", "A <public> intro", selection)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.files) != 6 {
		t.Fatal(len(s.files))
	}
	for name, b := range s.files {
		for _, private := range []string{"hiddenField", "hiddenOwner", "hiddenFile", "hiddenJournal", "hiddenDefault", "hiddenID", "hiddenBody", "Confidential", "secret branch", "secret child", "<script>alert", "<notes>", "private page"} {
			if strings.Contains(strings.ToLower(string(b)), strings.ToLower(private)) {
				t.Errorf("%s contains %q", name, private)
			}
		}
	}
	body := string(s.files[noteURL("pages/Orchard.md")])
	for _, want := range []string{"&lt;script&gt;", "<strong>autumn</strong>", noteURL("pages/Studio.md"), "Private note", "<li>", "<em>camera</em>", "data:image/svg+xml;base64,", "https://example.org", "<code>Code</code>"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in %.1600s", want, body)
		}
	}
	if !bytes.Contains(s.files[noteURL("pages/Studio.md")], []byte("Linked references")) {
		t.Error("missing backlinks")
	}
	delete(selection, "pages/Studio.md")
	next, err := h.a.buildSite("Field notes", "", selection)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range next.files {
		if strings.Contains(strings.ToLower(string(data)), "studio") {
			t.Errorf("removed page still in %s", name)
		}
	}
	if _, err := next.write(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"pages/Private.md", "pages/Missing.md"} {
		if _, err := h.a.buildSite("Test", "", map[string]bool{rel: true}); err == nil {
			t.Errorf("allowed %s", rel)
		}
	}
}

func TestPublishFlow(t *testing.T) {
	h := publishGraph(t)
	h.tt.SetSize(1200, 900)
	h.tt.Frame()
	h.click("More")
	h.tt.Frame()
	h.click("Publish…")
	h.tt.Frame()
	h.tt.Advance(time.Second)
	h.shown("1 selected", "Review site")
	h.click("Clear search")
	h.tt.Frame()
	h.click("Include Studio")
	h.tt.Frame()
	h.shown("2 selected")
	h.click("Review site")
	h.tt.Frame()
	h.shown("2 public notes", "Preview locally", "Export folder", "Publish to Cloudflare")
	p := &h.a.publish
	if p.review == nil || p.pending != nil {
		t.Fatal("review must stay local")
	}
	p.token = "not-persisted"
	h.a.savePublish()
	b, err := os.ReadFile(h.a.settingsFile)
	if err != nil || bytes.Contains(b, []byte(p.token)) {
		t.Fatal("credential saved", err)
	}
	p.pending = make(chan publishResult, 1)
	p.pending <- publishResult{url: "https://grove-example.example.workers.dev"}
	h.tt.Frame()
	if len(p.site.Live) != 2 || p.review != nil {
		t.Fatal("did not commit snapshot")
	}
	h.click("Clear selection")
	h.tt.Frame()
	h.click("Review site")
	h.tt.Frame()
	h.shown("Unpublish all notes", "Remove from the live site")
	if len(p.review.notes) != 0 || len(p.site.Live) != 2 {
		t.Fatal("selection changed live notes before publish")
	}
	h.click("‹ Edit selection")
	h.tt.Frame()
	if p.token != "" {
		t.Fatal("did not forget token")
	}
}

type cfTransport func(*http.Request) (*http.Response, error)

func (f cfTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPublishCloudflare(t *testing.T) {
	h := publishGraph(t)
	site, err := h.a.buildSite("Test", "", map[string]bool{"pages/Studio.md": true})
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"upload", "cached", "error"} {
		t.Run(mode, func(t *testing.T) {
			var calls int
			var hash string
			client := &http.Client{Transport: cfTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host != "api.cloudflare.com" {
					t.Fatal(r.URL)
				}
				auth := "Bearer token"
				result := "{}"
				switch calls {
				case 1:
					if !strings.HasSuffix(r.URL.Path, "/workers/subdomain") {
						t.Fatal(r.URL)
					}
					result = `{"subdomain":"sample"}`
				case 2:
					if !strings.HasSuffix(r.URL.Path, "/assets-upload-session") {
						t.Fatal(r.URL)
					}
					var body struct{ Manifest map[string]cfAsset }
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Fatal(err)
					}
					hash = body.Manifest["/index.html"].Hash
					if len(hash) != 32 || len(body.Manifest) != len(site.files) {
						t.Fatal(body)
					}
					result = fmt.Sprintf(`{"jwt":"upload","buckets":[[%q]]}`, hash)
					if mode == "cached" {
						result = `{"jwt":"complete","buckets":[]}`
						calls++
					}
				case 3:
					auth = "Bearer upload"
					if !strings.HasSuffix(r.URL.RequestURI(), "/assets/upload?base64=true") {
						t.Fatal(r.URL)
					}
					file, _, err := r.FormFile(hash)
					if err != nil {
						t.Fatal(err)
					}
					data, _ := io.ReadAll(file)
					file.Close()
					if string(data) != base64.StdEncoding.EncodeToString(site.files["index.html"]) {
						t.Fatal("different bytes sent")
					}
					if mode != "error" {
						result = `{"jwt":"complete"}`
					}
				case 4:
					if r.Method != "PUT" || !strings.Contains(r.FormValue("metadata"), `"jwt":"complete"`) {
						t.Fatal("incorrect deployment")
					}
				case 5:
					if r.Method != "POST" || !strings.HasSuffix(r.URL.Path, "/subdomain") {
						t.Fatal("missing route")
					}
					result = `{"enabled":true}`
				default:
					t.Fatal("unexpected request")
				}
				if r.Header.Get("Authorization") != auth {
					t.Fatal("wrong upload credential")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"success":true,"result":` + result + "}"))}, nil
			})}
			cf := cloudflare{client, strings.Repeat("a", 32), "grove-1234567812345678", "token"}
			address, err := cf.deploy(context.Background(), site)
			if mode == "error" {
				if err == nil || calls != 3 {
					t.Fatal("incomplete upload activated")
				}
			} else if err != nil || address != "https://grove-1234567812345678.sample.workers.dev" || calls != 5 {
				t.Fatal(address, err)
			}
		})
	}
}

func TestPublishedGraphAndFeatureUseOnlyPublicLinks(t *testing.T) {
	h := open(t, "pages/Start.md", map[string]string{
		"pages/Start.md":   "- [[Middle]]\n",
		"pages/Middle.md":  "- This is the paragraph that should appear in the public introduction.\n- [[End]]\n- [[Private]]\n",
		"pages/End.md":     "- End of the path.\n",
		"pages/Private.md": "- [[End]] [[Start]]\n",
	})
	s, err := h.a.buildSite("Journal", "Read <this>", map[string]bool{"pages/Start.md": true, "pages/Middle.md": true, "pages/End.md": true})
	if err != nil {
		t.Fatal(err)
	}
	index := string(s.files["index.html"])
	if !strings.Contains(index, "Read &lt;this&gt;") || !strings.Contains(index, `class="featured" href="`+noteURL("pages/Middle.md")+`"`) || !strings.Contains(index, "This is the paragraph") {
		t.Fatal("missing public introduction or incorrect featured note")
	}
	data := s.files["notes.js"]
	if bytes.Contains(data, []byte(noteURL("pages/Private.md"))) || !bytes.Contains(data, []byte(`"links":["`+noteURL("pages/End.md")+`"]`)) {
		t.Fatal("public edges", string(data))
	}
	empty, err := h.a.buildSite("Journal", "Previous intro", nil)
	if err != nil || bytes.Contains(empty.files["index.html"], []byte("Previous intro")) {
		t.Fatal("unpublished site still contains introduction", err)
	}
}

func TestClearPublishSelectionReturnsToBrowsing(t *testing.T) {
	h := publishGraph(t)
	h.tt.SetSize(1200, 900)
	h.a.openSettingsAt("Publish")
	h.tt.Frame()
	h.notShown("Review site")
	h.click("Include Studio")
	h.tt.Frame()
	h.click("Selected only")
	h.tt.Frame()
	h.click("Clear selection")
	h.tt.Frame()
	h.shown("0 selected", "Include Studio", "Include Orchard")
	h.notShown("Review site")
	if h.a.publish.pending != nil || h.a.publish.review != nil {
		t.Fatal("clearing created a publication")
	}
}
