package main

import (
	"errors"
	"os/exec"
	"strings"
)

type groveFailureKind string

const (
	groveGoMissing    groveFailureKind = "go-missing"
	groveGHMissing    groveFailureKind = "gh-missing"
	groveNotSignedIn  groveFailureKind = "not-signed-in"
	groveNoPermission groveFailureKind = "no-permission"
	groveRemoteAhead  groveFailureKind = "remote-ahead"
	groveCheckFailed  groveFailureKind = "check-failed"
	groveBuildFailed  groveFailureKind = "build-failed"
	groveTagExists    groveFailureKind = "tag-exists"
	groveOffline      groveFailureKind = "offline"
	groveReleaseLeft  groveFailureKind = "pushed-release-incomplete"
	grovePushUnknown  groveFailureKind = "push-unconfirmed"
	groveLocalFailure groveFailureKind = "local-failure"
)

type groveFailure struct {
	Kind    groveFailureKind
	Message string
	Step    string `json:",omitempty"`
	Tail    string `json:",omitempty"`
}

func (f *groveFailure) Error() string { return f.Message }

func groveOutputTail(out string, err error) string {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		out += "\n" + string(exit.Stderr)
	}
	runes := []rune(strings.TrimSpace(out))
	return string(runes[max(0, len(runes)-4000):])
}

// Git reports transport and remote rejections on stderr. Retain only a
// typed reason and a plain line for release failures involving GitHub.
func groveRemoteFailure(out string, err error, pushing bool) *groveFailure {
	line := strings.ToLower(groveOutputTail(out, err))
	has := func(words ...string) bool {
		for _, word := range words {
			if strings.Contains(line, word) {
				return true
			}
		}
		return false
	}
	switch {
	case has("authentication failed", "could not read username", "http 401"):
		return &groveFailure{Kind: groveNotSignedIn, Message: "Sign in to GitHub with gh auth login before publishing Grove."}
	case has("permission", "forbidden", "403", "protected branch", "repository not found", "rule violations", "hook declined"):
		return &groveFailure{Kind: groveNoPermission, Message: "This GitHub account can’t publish to the Grove repository."}
	case has("already exists"):
		return &groveFailure{Kind: groveTagExists, Message: "This Grove version’s tag already exists on GitHub."}
	case has("non-fast-forward", "fetch first", "stale info"):
		return &groveFailure{Kind: groveRemoteAhead, Message: "GitHub has newer Grove changes."}
	case pushing:
		return &groveFailure{Kind: grovePushUnknown, Message: "Couldn’t confirm the push of Grove’s main and tag. Retry Publish new version to resume."}
	default:
		return &groveFailure{Kind: groveOffline, Message: "Couldn’t reach GitHub to check Grove’s release."}
	}
}

func groveErrorDetails(err error) *groveFailure {
	var failure *groveFailure
	if errors.As(err, &failure) {
		return failure
	}
	return &groveFailure{Kind: groveLocalFailure, Message: err.Error()}
}

func groveCLIUnavailable(out string, err error) bool {
	line := strings.ToLower(groveOutputTail(out, err))
	for _, message := range []string{"could not resolve", "no such host", "dial tcp", "network is unreachable", "connection refused", "connection timed out"} {
		if strings.Contains(line, message) {
			return true
		}
	}
	return false
}
