//go:build e2e

package main

// The real-window run (e2e/) drives this build over MyGo's automation
// socket; release builds leave it out.
import _ "github.com/egoist/mygo/plugins/automation"
