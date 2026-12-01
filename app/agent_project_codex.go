package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func (b *codexBridge) projectCodexConfig() []string {
	quote := strconv.Quote
	args := []string{
		"-c", `default_permissions="grove-project"`,
		"-c", `features.shell_tool=true`,
		"-c", `features.codex_hooks=false`,
		"-c", `allow_login_shell=false`,
		"-c", `projects={` + quote(b.project) + `={trust_level="untrusted"}}`,
		"-c", `shell_environment_policy.inherit="none"`,
	}
	filesystem := []string{`":minimal"="read"`}
	fs := func(path, rule string) {
		filesystem = append(filesystem, quote(path)+"="+quote(rule))
	}
	env := func(key, value string) {
		args = append(args, "-c", `shell_environment_policy.set.`+key+"="+quote(value))
	}
	fs(b.project, "write")
	fs(filepath.Join(b.project, ".git"), "read")
	fs(filepath.Join(b.project, ".codex"), "deny")
	fs(b.work, "write")
	fs(filepath.Join(b.work, attachmentDirectory), "read")
	env("HOME", b.work)
	env("TMPDIR", b.work)
	env("GOCACHE", filepath.Join(b.work, "go-build"))
	env("GOPATH", filepath.Join(b.work, "go"))
	env("GOPROXY", "off")
	env("GOTOOLCHAIN", "auto")
	env("GOTELEMETRY", "off")
	env("GIT_CONFIG_NOSYSTEM", "1")
	env("GIT_OPTIONAL_LOCKS", "0")
	path := []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"}
	for _, dir := range []string{"/opt/homebrew", "/opt/zerobrew", "/usr/local"} {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			fs(dir, "read")
			path = append(path, filepath.Join(dir, "bin"))
		}
	}
	env("PATH", strings.Join(path, string(os.PathListSeparator)))
	if home, err := os.UserHomeDir(); err == nil {
		cache := filepath.Join(home, "go", "pkg", "mod")
		if canonical, err := filepath.EvalSymlinks(cache); err == nil && canonical == cache {
			fs(cache, "read")
			env("GOMODCACHE", cache)
		}
	}
	return append(args, "-c", `permissions={grove-project={network={enabled=false},filesystem={`+strings.Join(filesystem, ",")+`}}}`)
}
