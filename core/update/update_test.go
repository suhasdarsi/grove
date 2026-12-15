package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// fake is a release served locally, as GitHub's API and downloads would:
// the tests never reach GitHub.
type fake struct {
	srv        *httptest.Server
	version    string
	prerelease bool
	draft      bool
	dmg        []byte
	sums       string // checksums.txt; "" is the right one
	noAssets   bool   // the release's files not up yet
	hits       atomic.Int32
	agent      atomic.Value
}

func newFake(t *testing.T, version string) *fake {
	f := &fake{version: version, dmg: []byte("a disk image of Grove " + version)}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		f.agent.Store(r.Header.Get("User-Agent"))
		name := DMGName(f.version)
		switch r.URL.Path {
		case "/releases/latest":
			assets := []map[string]any{
				{"name": name, "browser_download_url": f.srv.URL + "/dl/" + name, "size": len(f.dmg)},
				{"name": "checksums.txt", "browser_download_url": f.srv.URL + "/dl/checksums.txt", "size": 100},
			}
			if f.noAssets {
				assets = nil
			}
			json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v" + f.version, "html_url": f.srv.URL + "/page", "body": "What's new",
				"draft": f.draft, "prerelease": f.prerelease, "assets": assets,
			})
		case "/dl/" + name:
			w.Write(f.dmg)
		case "/dl/checksums.txt":
			if f.sums != "" {
				fmt.Fprint(w, f.sums)
				return
			}
			sum := sha256.Sum256(f.dmg)
			fmt.Fprintf(w, "%x  grove-%s-src.tar.gz\n%s  %s\n", sha256.Sum256(nil), f.version, hex.EncodeToString(sum[:]), name)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	t.Setenv("GROVE_UPDATE_URL", f.srv.URL)
	return f
}

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"0.3.0", "0.2.0", 1},
		{"0.10.0", "0.9.0", 1},
		{"0.9.0", "0.10.0", -1},
		{"1.0", "1.0.0", 0},
		{"1.0.1", "1.0", 1},
		{"v0.3.0", "0.3.0", 0},
		{"2.0.0", "10.0.0", -1},
		{"0.2.0", "0.2.0", 0},
		{"0.3.0-beta1", "0.2.0", -1}, // no plain version: never newer
		{"", "0.1.0", -1},
		{"0.1.0", "", 1},
	} {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestOnlyANewerVersionIsOffered(t *testing.T) {
	for _, c := range []struct {
		latest, current string
		offered         bool
	}{
		{"0.3.0", "0.2.0", true},
		{"0.10.0", "0.9.0", true},
		{"0.2.0", "0.2.0", false},
		{"0.1.9", "0.2.0", false},
		{"0.9.0", "0.10.0", false},
	} {
		f := newFake(t, c.latest)
		r, err := New(c.current).Check(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if (r != nil) != c.offered {
			t.Errorf("latest %s, running %s: offered %v", c.latest, c.current, r != nil)
		}
		if r != nil && (r.Version != c.latest || r.DMG.Name != "grove-"+c.latest+"-arm64.dmg" || r.Page != f.srv.URL+"/page") {
			t.Errorf("release %+v", r)
		}
	}
}

func TestPreReleasesAndDraftsAreIgnored(t *testing.T) {
	f := newFake(t, "0.3.0")
	f.prerelease = true
	if r, err := New("0.2.0").Check(context.Background()); r != nil || err != nil {
		t.Fatalf("a pre-release was offered: %+v %v", r, err)
	}
	f.prerelease, f.draft = false, true
	if r, _ := New("0.2.0").Check(context.Background()); r != nil {
		t.Fatal("a draft was offered")
	}
	f.draft, f.version = false, "0.3.0-beta.1"
	if r, _ := New("0.2.0").Check(context.Background()); r != nil {
		t.Fatal("a beta tag was offered")
	}
}

func TestADevelopmentBuildIsNeverOfferedAndNeverAsks(t *testing.T) {
	f := newFake(t, "9.9.9")
	if r, err := New("").Check(context.Background()); r != nil || err != nil {
		t.Fatalf("offered %+v %v", r, err)
	}
	if f.hits.Load() != 0 {
		t.Fatal("a development build asked for the latest release")
	}
}

func TestTheRequestCarriesOnlyTheVersion(t *testing.T) {
	f := newFake(t, "0.3.0")
	if _, err := New("0.2.0").Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if ua := f.agent.Load(); ua != "Grove/0.2.0" {
		t.Fatalf("user agent %q", ua)
	}
}

func TestOfflineIsErrOffline(t *testing.T) {
	f := newFake(t, "0.3.0")
	f.srv.Close()
	_, err := New("0.2.0").Check(context.Background())
	if !errors.Is(err, ErrOffline) {
		t.Fatalf("err %v, want ErrOffline", err)
	}
}

func TestDownloadChecksTheSum(t *testing.T) {
	f := newFake(t, "0.3.0")
	u := New("0.2.0")
	r, err := u.Check(context.Background())
	if err != nil || r == nil {
		t.Fatal(r, err)
	}
	dir := t.TempDir()
	var last float64
	path, err := u.Download(context.Background(), r, dir, func(p float64) { last = p })
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != string(f.dmg) || last != 1 {
		t.Fatalf("downloaded %q, progress %v", b, last)
	}

	// a mismatch is refused and nothing is kept
	f.sums = fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("another file")), r.DMG.Name)
	dir = t.TempDir()
	if _, err := u.Download(context.Background(), r, dir, nil); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("a wrong checksum: %v", err)
	}
	if es, _ := os.ReadDir(dir); len(es) != 0 {
		t.Fatalf("the refused download was kept: %v", es)
	}
	f.sums = "0123  other.dmg\n"
	if _, err := u.Download(context.Background(), r, t.TempDir(), nil); err == nil {
		t.Fatal("a checksums.txt without the dmg was accepted")
	}
}

func TestParseChecksums(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	data := "# Grove 0.3.0\n\n" + strings.Repeat("cd", 32) + "  grove-0.3.0-src.tar.gz\n" + sum + " *grove-0.3.0-arm64.dmg\n"
	b, err := ParseChecksums([]byte(data), "grove-0.3.0-arm64.dmg")
	if err != nil || hex.EncodeToString(b) != sum {
		t.Fatalf("%x %v", b, err)
	}
	if _, err := ParseChecksums([]byte("abc  grove-0.3.0-arm64.dmg\n"), "grove-0.3.0-arm64.dmg"); err == nil {
		t.Fatal("a short sum was accepted")
	}
}

func TestOnlyGitHubIsFetchedFrom(t *testing.T) {
	f := newFake(t, "0.3.0")
	os.Unsetenv("GROVE_UPDATE_URL")
	u := New("0.2.0")
	if u.Base != DefaultBase {
		t.Fatalf("base %q", u.Base)
	}
	err := u.get(context.Background(), f.srv.URL+"/releases/latest", maxAPI, &strings.Builder{}, nil)
	if !errors.Is(err, ErrRefused) || f.hits.Load() != 0 {
		t.Fatalf("a local address was fetched: %v, %d hits", err, f.hits.Load())
	}
	for addr, ok := range map[string]bool{
		"https://github.com/suhasdarsi/grove/releases/download/v0.3.0/x.dmg": true,
		"https://objects.githubusercontent.com/x":                            true,
		"https://release-assets.githubusercontent.com/x":                     true,
		"http://github.com/x":                                                false,
		"https://example.com/x":                                              false,
		"https://github.com.evil.example/x":                                  false,
	} {
		l, _ := url.Parse(addr)
		redirect := u.client.CheckRedirect(&http.Request{URL: l}, nil)
		if (redirect == nil) != ok {
			t.Errorf("redirect to %s: %v", addr, redirect)
		}
	}
}

func TestADownloadOverTheCapIsRefused(t *testing.T) {
	f := newFake(t, "0.3.0")
	u := New("0.2.0")
	err := u.get(context.Background(), f.srv.URL+"/dl/"+DMGName("0.3.0"), 4, &strings.Builder{}, nil)
	if err == nil || !strings.Contains(err.Error(), "more than 4") {
		t.Fatalf("err %v", err)
	}
}

// A download Grove quit during is removed at the next launch; one under
// way (its lock held) stays, and so does a folder not known to be
// Grove's.
func TestCleanupDownloadsRemovesOnlyStaleOnes(t *testing.T) {
	tmp := t.TempDir()
	stale := filepath.Join(tmp, DownloadPrefix+"old")
	live := filepath.Join(tmp, DownloadPrefix+"live")
	other := filepath.Join(tmp, DownloadPrefix+"someone else's")
	for _, d := range []string{stale, live, other} {
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "grove.dmg"), []byte("part"), 0o644)
	}
	r, err := HoldDownload(stale) // held once, by a Grove that quit
	if err != nil {
		t.Fatal(err)
	}
	r()
	release, err := HoldDownload(live)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	CleanupDownloads(tmp)
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("kept a stale download")
	}
	if _, err := os.Stat(live); err != nil {
		t.Error("removed a download under way")
	}
	if _, err := os.Stat(other); err != nil {
		t.Error("removed a folder not Grove's")
	}
}

// A newer release whose files are not up yet is ErrUnfinished, never "up
// to date"; the running version's own, so, is nothing to wait for.
func TestAReleaseWithoutItsFilesIsUnfinished(t *testing.T) {
	f := newFake(t, "0.3.0")
	f.noAssets = true
	if r, err := New("0.2.0").Check(context.Background()); r != nil || !errors.Is(err, ErrUnfinished) {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err := New("0.3.0").Check(context.Background()); r != nil || err != nil {
		t.Fatalf("own release: %+v %v", r, err)
	}
}
