// Package update finds, downloads and installs a newer Grove (SPEC.md,
// Updates): the latest release of suhasdarsi/grove on GitHub, its
// grove-<version>-arm64.dmg checked against its checksums.txt, mounted
// read-only, and its Grove.app swapped in beside the running one. It
// knows nothing of the window; every failure leaves the installed app
// as it was.
package update

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DefaultBase is the repository whose releases are Grove's;
// GROVE_UPDATE_URL replaces it (the tests' fake release).
const DefaultBase = "https://api.github.com/repos/suhasdarsi/grove"

// The most a download may be: the dmg, and checksums.txt.
const (
	maxDMG  = 512 << 20
	maxSums = 64 << 10
	maxAPI  = 1 << 20
)

// githubHosts are the only hosts fetched from, over HTTPS, unless the base
// is overridden: the API, release pages, and where GitHub redirects a
// release download.
var githubHosts = map[string]bool{
	"api.github.com":                       true,
	"github.com":                           true,
	"objects.githubusercontent.com":        true,
	"release-assets.githubusercontent.com": true,
}

// ErrOffline is a check or download that could not reach the server;
// ErrRefused an address that is not GitHub's.
var (
	ErrOffline = errors.New("couldn't reach GitHub")
	ErrRefused = errors.New("refused to download from")
	// ErrUnfinished is a newer release whose disk image or checksums are
	// not up yet (still being published): not "up to date".
	ErrUnfinished = errors.New("a newer version is still being published")
)

// Release is the latest release, as Grove needs it.
type Release struct {
	Version string // "0.3.0", without the tag's v
	Page    string // the release's page, with its notes
	Notes   string // the notes, as Markdown
	DMG     Asset  // grove-<version>-arm64.dmg
	Sums    Asset  // checksums.txt
}

// Asset is a file of a release.
type Asset struct {
	Name string
	URL  string
	Size int64
}

// Updater checks for and downloads releases for the version running.
type Updater struct {
	Current string // the running version; "" (a development build) is never updated
	Base    string // the repository's API address
	open    bool   // Base was overridden: any host and plain HTTP are allowed
	client  *http.Client
}

// New is an Updater for version current, at GROVE_UPDATE_URL if set.
func New(current string) *Updater {
	u := &Updater{Current: strings.TrimPrefix(current, "v"), Base: DefaultBase}
	if v := os.Getenv("GROVE_UPDATE_URL"); v != "" {
		u.Base, u.open = strings.TrimRight(v, "/"), true
	}
	u.client = &http.Client{
		Timeout: 15 * time.Minute, // a slow dmg; the check has its own context
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			return u.allowed(req.URL)
		},
	}
	return u
}

// allowed refuses any address but GitHub's over HTTPS, unless the base
// was overridden.
func (u *Updater) allowed(l *url.URL) error {
	if u.open {
		return nil
	}
	if l.Scheme != "https" || !githubHosts[strings.ToLower(l.Hostname())] {
		return fmt.Errorf("%w %s", ErrRefused, l.Host)
	}
	return nil
}

// get fetches addr, at most limit bytes, reporting progress.
func (u *Updater) get(ctx context.Context, addr string, limit int64, w io.Writer, progress func(done, total int64)) error {
	l, err := url.Parse(addr)
	if err != nil {
		return err
	}
	if err := u.allowed(l); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return err
	}
	// Nothing about the user or their notes: the version only.
	req.Header.Set("User-Agent", "Grove/"+pick(u.Current, "dev"))
	if strings.Contains(addr, "/repos/") {
		req.Header.Set("Accept", "application/vnd.github+json")
	} else {
		req.Header.Set("Accept", "application/octet-stream")
	}
	resp, err := u.client.Do(req)
	if err != nil {
		if errors.Is(err, ErrRefused) || ctx.Err() != nil {
			return err
		}
		return fmt.Errorf("%w: %v", ErrOffline, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", l.Path, resp.Status)
	}
	total := resp.ContentLength
	if total > limit {
		return fmt.Errorf("%s is %d bytes, more than %d", filepath.Base(l.Path), total, limit)
	}
	var done int64
	buf := make([]byte, 64<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			done += int64(n)
			if done > limit {
				return fmt.Errorf("%s is more than %d bytes", filepath.Base(l.Path), limit)
			}
			if _, err := w.Write(buf[:n]); err != nil {
				return err
			}
			if progress != nil {
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			return nil
		}
		if rerr != nil {
			return fmt.Errorf("%w: %v", ErrOffline, rerr)
		}
	}
}

// Latest is the latest release, nil if it is a draft or a pre-release.
// One that lacks its dmg or checksums.txt is ErrUnfinished, with its
// version (unfinished).
func (u *Updater) Latest(ctx context.Context) (*Release, error) {
	var buf bytes.Buffer
	if err := u.get(ctx, u.Base+"/releases/latest", maxAPI, &buf, nil); err != nil {
		return nil, err
	}
	var r struct {
		Tag        string `json:"tag_name"`
		Page       string `json:"html_url"`
		Body       string `json:"body"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(buf.Bytes(), &r); err != nil {
		return nil, fmt.Errorf("the release could not be read: %v", err)
	}
	if r.Draft || r.Prerelease {
		return nil, nil
	}
	v := strings.TrimPrefix(r.Tag, "v")
	if _, ok := parse(v); !ok {
		return nil, nil // a tag that is no plain version (0.3.0-beta1) is a pre-release
	}
	rel := &Release{Version: v, Page: r.Page, Notes: r.Body}
	for _, a := range r.Assets {
		switch a.Name {
		case DMGName(v):
			rel.DMG = Asset{a.Name, a.URL, a.Size}
		case "checksums.txt":
			rel.Sums = Asset{a.Name, a.URL, a.Size}
		}
	}
	if rel.DMG.URL == "" || rel.Sums.URL == "" {
		return nil, unfinished{v}
	}
	return rel, nil
}

// unfinished is ErrUnfinished for one version.
type unfinished struct{ version string }

func (e unfinished) Error() string { return ErrUnfinished.Error() + " (" + e.version + ")" }
func (e unfinished) Unwrap() error { return ErrUnfinished }

// Check is the latest release if it is newer than the running version,
// else nil: never for a development build.
func (u *Updater) Check(ctx context.Context) (*Release, error) {
	if _, ok := parse(u.Current); !ok {
		return nil, nil
	}
	r, err := u.Latest(ctx)
	var unf unfinished
	if errors.As(err, &unf) && !Newer(unf.version, u.Current) {
		return nil, nil // this version's own release, or an older one: nothing to wait for
	}
	if err != nil || r == nil || !Newer(r.Version, u.Current) {
		return nil, err
	}
	return r, nil
}

// DMGName is the release's disk image for Apple silicon.
func DMGName(version string) string { return "grove-" + version + "-arm64.dmg" }

// Download fetches r's dmg into dir and returns its path, refusing it
// (and removing it) unless its SHA-256 is the one checksums.txt gives.
// progress gets the fraction done, 0 to 1.
func (u *Updater) Download(ctx context.Context, r *Release, dir string, progress func(float64)) (string, error) {
	var sums bytes.Buffer
	if err := u.get(ctx, r.Sums.URL, maxSums, &sums, nil); err != nil {
		return "", err
	}
	want, err := ParseChecksums(sums.Bytes(), r.DMG.Name)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, r.DMG.Name)
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	err = u.get(ctx, r.DMG.URL, maxDMG, io.MultiWriter(f, h), func(done, total int64) {
		if total <= 0 {
			total = r.DMG.Size
		}
		if progress != nil && total > 0 {
			progress(min(float64(done)/float64(total), 1))
		}
	})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && !bytes.Equal(h.Sum(nil), want) {
		err = errors.New("the download's checksum doesn't match")
	}
	if err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

// DownloadPrefix starts the name of the temporary folder a download
// goes into.
const DownloadPrefix = "grove-update-"

// downloadLock marks a download folder as Grove's, and is locked while
// its download runs.
const downloadLock = ".grove-download.lock"

// HoldDownload marks dir as a download under way, until the returned
// release; CleanupDownloads leaves it alone till then. An error is a
// folder it could not hold (another Grove's cleanup took it): nothing is
// to be downloaded into it.
func HoldDownload(dir string) (func(), error) {
	release, ok := tryLock(filepath.Join(dir, downloadLock), true)
	if !ok {
		return nil, errors.New("the download folder was taken by another Grove's cleanup; try again")
	}
	return release, nil
}

// CleanupDownloads removes what downloads left in tmp when Grove quit
// during one: each download folder of Grove's (its lock file in it) whose
// lock no Grove holds. A folder without the lock file is not known to be
// Grove's and stays.
func CleanupDownloads(tmp string) {
	ms, _ := filepath.Glob(filepath.Join(tmp, DownloadPrefix+"*"))
	for _, m := range ms {
		release, ok := tryLock(filepath.Join(m, downloadLock), false)
		if !ok {
			continue
		}
		os.RemoveAll(m)
		release()
	}
}

// ParseChecksums finds name's SHA-256 in a checksums.txt as shasum -a 256
// writes it: one "<64 hex digits>  <file name>" per line (a "*" before the
// name, binary mode, is allowed; blank lines and # comments are skipped).
func ParseChecksums(data []byte, name string) ([]byte, error) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		sum, file, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		file = strings.TrimPrefix(strings.TrimSpace(file), "*")
		if file != name {
			continue
		}
		b, err := hex.DecodeString(sum)
		if err != nil || len(b) != sha256.Size {
			return nil, fmt.Errorf("checksums.txt: a bad SHA-256 for %s", name)
		}
		return b, nil
	}
	return nil, fmt.Errorf("checksums.txt has no SHA-256 for %s", name)
}

// parse reads "1.2.3" (or "1.2", "1") as numbers; a suffix such as
// "-beta1" or anything not a number is no version.
func parse(v string) ([]int, bool) {
	if v == "" {
		return nil, false
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || p == "" || p[0] == '+' || p[0] == '-' {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// Compare compares two versions as numbers, part by part (0.10.0 is
// newer than 0.9.0, 1.0 is 1.0.0): -1, 0 or 1. A version that does not
// parse is older than any that does.
func Compare(a, b string) int {
	pa, oka := parse(strings.TrimPrefix(a, "v"))
	pb, okb := parse(strings.TrimPrefix(b, "v"))
	switch {
	case !oka && !okb:
		return 0
	case !oka:
		return -1
	case !okb:
		return 1
	}
	for i := range max(len(pa), len(pb)) {
		x, y := 0, 0
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// Newer reports whether version a is newer than b.
func Newer(a, b string) bool { return Compare(a, b) > 0 }

func pick(s, or string) string {
	if s == "" {
		return or
	}
	return s
}
