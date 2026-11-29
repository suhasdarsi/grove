//go:build e2e

package e2e

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	appBin    string
	buildErr  error
	buildOut  []byte
)

// grove builds the app once per run (or takes GROVE_APP) and returns its
// executable.
func grove(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		app := os.Getenv("GROVE_APP")
		if app == "" {
			out, err := os.MkdirTemp("", "grove-e2e-build-")
			if err != nil {
				buildErr = err
				return
			}
			cmd := exec.Command("go", "tool", "mygo", "build", "-debug", "-o", out)
			cmd.Dir = filepath.Join("..", "app")
			cmd.Env = append(os.Environ(), "GOFLAGS=-tags=e2e")
			buildOut, buildErr = cmd.CombinedOutput()
			app = filepath.Join(out, "darwin-"+runtime.GOARCH, "Grove.app")
		}
		appBin = filepath.Join(app, "Contents", "MacOS", "Grove")
		if _, err := os.Stat(appBin); err != nil && buildErr == nil {
			buildErr = err
		}
	})
	if buildErr != nil {
		t.Fatalf("build: %v\n%s", buildErr, buildOut)
	}
	return appBin
}

// running is one launched window, with its stderr lines.
type running struct {
	*win
	cmd    *exec.Cmd
	start  time.Time
	mu     sync.Mutex
	stderr []string
	treeAt time.Duration // launch to the first tree with the page's content
}

func (r *running) errLines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.stderr...)
}

// open launches the app on graph, with HOME in a temporary folder, and
// waits for a tree that shows ready.
func open(t *testing.T, graph, ready string, env ...string) *running {
	t.Helper()
	bin := grove(t)
	home := t.TempDir()
	// A short path: unix socket paths are limited to about 100 bytes.
	sockDir, err := os.MkdirTemp("/tmp", "grove-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(sockDir) })
	sock := filepath.Join(sockDir, "a.sock")
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"GROVE_GRAPH="+graph,
		"MYGO_AUTOMATION="+sock,
		"GROVE_TIMING=1",
	)
	cmd.Env = append(cmd.Env, env...)
	pipe, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	r := &running{cmd: cmd}
	r.start = time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Only the process this test started.
		cmd.Process.Kill()
		cmd.Wait()
	})
	go func() {
		sc := bufio.NewScanner(pipe)
		for sc.Scan() {
			r.mu.Lock()
			r.stderr = append(r.stderr, sc.Text())
			r.mu.Unlock()
		}
	}()
	r.win = dial(t, sock, graph)
	deadline := time.Now().Add(30 * time.Second)
	for {
		if res, err := r.call("tree", nil); err == nil && strings.Contains(string(res), ready) {
			r.treeAt = time.Since(r.start)
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("window never showed %q; stderr %q", ready, r.errLines())
		}
		time.Sleep(5 * time.Millisecond)
	}
	return r
}

// timing is the "first frame painted" time the app printed, or "".
func (r *running) timing(what string) string {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, l := range r.errLines() {
			if strings.Contains(l, "first frame "+what) {
				return l
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	return ""
}

// graph writes files (relative path to content) into a new graph folder.
func graph(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"pages", "journals"} {
		os.MkdirAll(filepath.Join(dir, sub), 0o755)
	}
	for rel, s := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
